package adapters

import (
	"context"
	"time"

	"github.com/midsbie/monke/internal/client/stdio"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/pkg/tui"
	"github.com/rs/zerolog/log"
)

// TUIAdapter consumes stdio client events and forwards them to the TUI event sink.
type TUIAdapter struct {
	store transcript.Store
	ui    tui.Events
	c     *stdio.Client
}

func NewTUIAdapter(store transcript.Store, ui tui.Events, c *stdio.Client) *TUIAdapter {
	return &TUIAdapter{store: store, ui: ui, c: c}
}

// Run consumes client events until context is done or channel closes.
func (a *TUIAdapter) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			log.Info().Msg("TUI adapter context done")
			return

		case ev, ok := <-a.c.Events():
			if !ok {
				log.Info().Msg("Client events channel closed")
				return
			}

			a.forward(ev)
		}
	}
}

func (a *TUIAdapter) forward(ev stdio.ClientEvent) {
	log.Debug().Interface("event", ev).Msg("TUI adapter forwarding event")

	switch e := ev.(type) {
	case stdio.AssistantChunkEvent:
		a.store.Append(transcript.AssistantDelta{At: time.Now(), Text: e.Text})

	case stdio.AssistantDoneEvent:
		a.store.Append(transcript.AssistantDone{At: time.Now()})

	case stdio.ToolStartEvent:
		a.store.Append(transcript.ToolStart{At: time.Now(), CorrID: e.CorrID, Name: e.Name, Preview: e.Preview})

	case stdio.ToolEndEvent:
		a.store.Append(transcript.ToolEnd{At: time.Now(), CorrID: e.CorrID, Name: e.Name, Summary: e.Summary, Ms: e.Ms, Metrics: e.Metrics, Output: e.Output})

	case stdio.AuthRequestClosedEvent:
		a.ui.CloseModal()

	case stdio.UsageEvent:
		a.store.Append(transcript.Usage{At: time.Now(), In: e.In, Out: e.Out, Cached: e.Cached})

	case stdio.TerminatedEvent:
		a.store.Append(transcript.Terminated{At: time.Now(), Status: e.Status})

	case stdio.ErrorEvent:
		msg := "unknown error"
		if e.Err != nil {
			msg = e.Err.Error()
		}
		a.store.Append(transcript.Error{At: time.Now(), Msg: msg})

	case stdio.AuthRequestEvent:
		corrID := e.CorrID
		a.ui.ToolAuthRequest(e.Name, e.Preview, func(allowed bool) {
			_ = a.c.AuthorizeTool(corrID, allowed)
			return
		})
	}
}

// Forward maps a single client event to UI calls (useful for seed/dev helpers).
func (a *TUIAdapter) Forward(ev stdio.ClientEvent) { a.forward(ev) }
