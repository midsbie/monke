package server

import (
	"context"
	"fmt"
	"sync"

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
	resMu  sync.Mutex
	result appagent.TurnResult
	out    appagent.EventOut
}

func newTurn(parent context.Context, streamer turnStreamer, auth agent.Authorizer, text string, out appagent.EventOut) (*turn, error) {
	ctx, cancel := context.WithCancel(parent)

	stream, err := streamer.StreamWithToolExecution(ctx, text, auth, out)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to start agent stream: %w", err)
	}

	t := &turn{
		stream: stream,
		cancel: cancel,
		done:   make(chan struct{}),
		out:    out,
	}

	// Wait for stream completion and capture authoritative result
	go func() {
		resp, err := stream.Wait()
		t.resMu.Lock()
		if resp != nil {
			t.result = appagent.TurnResult{
				StopReason: resp.StopReason,
				Usage:      resp.Usage,
				Err:        err,
			}
		} else {
			t.result = appagent.TurnResult{Err: err}
		}
		t.resMu.Unlock()
		close(t.done)
	}()

	return t, nil
}

// Events returns the stream's event channel directly (no copying)
func (t *turn) Events() <-chan events.Event {
	return t.out.Events()
}

func (t *turn) Cancel() {
	t.cancel()
	t.stream.Cancel()
}

func (t *turn) Wait() appagent.TurnResult {
	<-t.done
	t.resMu.Lock()
	defer t.resMu.Unlock()
	return t.result
}
