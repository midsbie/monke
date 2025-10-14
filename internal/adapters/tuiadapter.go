package adapters

import (
	"context"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/pkg/transcript"
	"github.com/midsbie/monke/pkg/tui"
	"github.com/rs/zerolog/log"
)

// TUIAdapter maps client domain events to transcript entries.
type TUIAdapter struct {
	store transcript.Store
	ui    tui.Events
}

func NewTUIAdapter(store transcript.Store, ui tui.Events) *TUIAdapter {
	return &TUIAdapter{store: store, ui: ui}
}

// Run keeps the adapter alive until context is cancelled.
// Event forwarding happens via Forward(), which is called from the main event loop.
func (a *TUIAdapter) Run(ctx context.Context) {
	<-ctx.Done()
	log.Info().Msg("TUI adapter context done")
}

// Forward maps a single client event to transcript entries.
func (a *TUIAdapter) Forward(ev any) { a.forward(ev) }

func (a *TUIAdapter) forward(ev any) {
	log.Debug().Interface("event", ev).Msg("TUI adapter forwarding event")

	switch e := ev.(type) {
	case events.AssistantChunkEvent:
		if e.Text != "" {
			a.store.Append(transcript.AssistantDelta{At: e.At, Text: e.Text})
		}

	case events.AssistantDoneEvent:
		a.store.Append(transcript.AssistantDone{At: e.At})
		if e.Meta != nil && e.Meta.Usage != nil {
			a.store.Append(transcript.Usage{At: e.At, In: e.Meta.Usage.Input, Out: e.Meta.Usage.Output, Cached: e.Meta.Usage.Cached})
		}

	case events.ToolCallStartEvent:
		a.store.Append(transcript.ToolStart{At: e.At, CorrID: e.CallID, Name: e.Name, Preview: e.Preview})

	case events.ToolResultEvent:
		a.store.Append(transcript.ToolEnd{At: e.At, CorrID: e.CallID, Name: e.Name, Summary: e.Summary, Ms: e.Duration.Milliseconds(), Metrics: e.Metrics, Output: e.Output})

	case events.UsageUpdateEvent:
		a.store.Append(transcript.Usage{At: e.At, In: e.Usage.Input, Out: e.Usage.Output, Cached: e.Usage.Cached})

	case events.TerminatedEvent:
		a.store.Append(transcript.Terminated{At: e.At, StopReason: mapStopReasonToTranscript(e.StopReason)})

	case events.ErrorEvent:
		// Use structured error message from event
		msg := e.Message
		if msg == "" {
			msg = "unknown error"
		}
		a.store.Append(transcript.Error{At: e.At, Msg: msg})

	default:
		log.Debug().Type("event", ev).Msg("Unhandled event type in TUI adapter")
	}
}

func mapStopReasonToTranscript(stopReason types.StopReason) transcript.StopReason {
	switch stopReason {
	case types.StopReasonMaxTurnExceeded:
		return transcript.StopReasonMaxTurns
	case types.StopReasonCancelled:
		return transcript.StopReasonCancelled
	case types.StopReasonEndTurn:
		return transcript.StopReasonEndTurn
	case types.StopReasonUnknown:
		return transcript.StopReasonUnknown
	default:
		return transcript.StopReasonUnknown
	}
}
