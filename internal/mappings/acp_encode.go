package mappings

import (
	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/events"
)

// EventToACPUpdate maps internal events to ACP SessionUpdate for transport.
// Returns nil if there is no meaningful ACP update for the event.
// Token usage metadata is preserved in event.Meta when present.
func EventToACPUpdate(ev events.Transportable) (*acp.SessionUpdate, any) {
	switch e := ev.(type) {
	case events.AssistantChunkEvent:
		upd := acp.UpdateAgentMessageText(e.Text)
		return &upd, e.Meta

	case events.ToolCallStartEvent:
		title := e.Preview
		if title == "" {
			title = e.Name
		}
		upd := acp.StartToolCall(acp.ToolCallId(e.CallID), title)
		return &upd, nil

	case events.ToolResultEvent:
		status := acp.ToolCallStatusCompleted
		if !e.Success {
			status = acp.ToolCallStatusFailed
		}
		opts := []acp.ToolCallUpdateOpt{acp.WithUpdateStatus(status)}
		if e.Output != "" {
			opts = append(opts, acp.WithUpdateContent(ACPToolCallTextBlockContent(e.Output)))
		}
		if e.Summary != "" {
			opts = append(opts, acp.WithUpdateTitle(e.Summary))
		}
		upd := acp.UpdateToolCall(acp.ToolCallId(e.CallID), opts...)
		return &upd, nil

	default:
		return nil, nil
	}
}

func ACPToolCallTextBlockContent(blocks ...string) []acp.ToolCallContent {
	content := []acp.ToolCallContent{}

	for _, b := range blocks {
		if b != "" {
			content = append(content, acp.ToolContent(acp.TextBlock(b)))
		}
	}

	return content
}
