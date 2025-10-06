package adapters

import (
	"context"

	"github.com/midsbie/monke/internal/client/stdio"
	"github.com/midsbie/monke/pkg/tui"
	"github.com/rs/zerolog/log"
)

// TUIAdapter consumes stdio client events and forwards them to the TUI event sink.
type TUIAdapter struct {
	ui tui.Events
	c  *stdio.Client
}

func NewTUIAdapter(ui tui.Events, c *stdio.Client) *TUIAdapter { return &TUIAdapter{ui: ui, c: c} }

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
	switch e := ev.(type) {
	case stdio.AssistantChunkEvent:
		a.ui.AgentTextChunk(e.Text)

	case stdio.AssistantDoneEvent:
		a.ui.AgentTextDone()

	case stdio.ToolStartEvent:
		a.ui.ToolStart(e.CorrID, e.Name, e.Preview)

	case stdio.ToolEndEvent:
		a.ui.ToolEnd(e.CorrID, e.Name, e.Summary, e.Ms, e.Metrics)

	case stdio.UsageEvent:
		a.ui.Usage(e.In, e.Out, e.Cached)

	case stdio.TerminatedEvent:
		msg := "\n[Done]\n"
		if e.Status == "max_rounds_exceeded" {
			msg = "\n[Agent stopped: max tool rounds exceeded]\n"
		}
		a.ui.Status("", msg, "")

	case stdio.ErrorEvent:
		if e.Err != nil {
			a.ui.Error(e.Err.Error())
		} else {
			a.ui.Error("unknown error")
		}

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
