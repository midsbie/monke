package server

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/midsbie/monke/internal/agent"
	appagent "github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/events"
)

// turn is a thin wrapper around agent.Stream that adapts it to the Turn interface.
// It eliminates event copying and uses stream.Wait() for authoritative results.
type turn struct {
	stream *agent.Stream
	cancel context.CancelFunc
	done   chan struct{}
	result appagent.TurnResult
	events chan events.Event
}

// chanPublisher implements agent.EventPublisher by sending events onto a channel.
// It honours ctx.Done() to avoid blocking indefinitely when the turn context is
// cancelled or the caller no longer cares about the result.
type chanPublisher struct {
	ch chan<- events.Event
}

func (p *chanPublisher) Publish(ctx context.Context, ev events.Event) bool {
	select {
	case <-ctx.Done():
		return false
	case p.ch <- ev:
		return true
	}
}

func newTurn(parent context.Context, streamer turnStreamer, auth agent.Authorizer, text string) (*turn, error) {
	ctx, cancel := context.WithCancel(parent)

	eventsCh := make(chan events.Event, 16)
	pub := &chanPublisher{ch: eventsCh}

	stream, err := streamer.StreamWithToolExecution(ctx, text, auth, pub)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to start agent stream: %w", err)
	}

	t := &turn{
		stream: stream,
		cancel: cancel,
		done:   make(chan struct{}),
		events: eventsCh,
	}

	// Wait for stream completion and capture authoritative result
	go func() {
		resp, err := stream.Wait()
		if resp != nil {
			t.result = appagent.TurnResult{
				StopReason: resp.StopReason,
				Usage:      resp.Usage,
				Err:        err,
			}
			slog.Debug("Agent stream completed",
				"stop_reason", resp.StopReason.String(),
				"usage", resp.Usage,
				"err", err)
		} else {
			t.result = appagent.TurnResult{Err: err}
			slog.Debug("Agent stream completed with nil response", "err", err)
		}

		// All agent event production has stopped once stream.Wait() returns, so it is now
		// safe to close the events channel to signal completion to readers.
		close(t.events)
		close(t.done)
	}()

	return t, nil
}

// Events returns the stream's event channel directly (no copying)
func (t *turn) Events() <-chan events.Event {
	return t.events
}

func (t *turn) Cancel() {
	t.cancel()
	t.stream.Cancel()
}

func (t *turn) Wait() appagent.TurnResult {
	<-t.done
	return t.result
}
