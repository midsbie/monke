package mappings

import (
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/events"
)

// ACPNotificationToAgentEvents maps an ACP session notification into domain events.
// Uses explicit field checks on the SessionUpdate variants (no reflection/JSON).
func ACPNotificationToAgentEvents(n acp.SessionNotification) []events.Event {
	var upd *acp.SessionUpdate
	switch u := any(n.Update).(type) {
	case acp.SessionUpdate:
		upd = &u
	case *acp.SessionUpdate:
		upd = u
	default:
		return nil
	}

	var out []events.Event

	if upd.AgentMessageChunk != nil {
		out = acpAgentMessageChunkToEv(upd.AgentMessageChunk, out)
	}

	if upd.ToolCall != nil {
		out = acpToolCallToEv(upd.ToolCall, out)
	}

	if upd.ToolCallUpdate != nil {
		out = acpUpdateToolCallUpdateToEv(upd.ToolCallUpdate, out)
	}

	// TODO: Map additional variants when needed:
	// - upd.UserMessageChunk
	// - upd.AgentThoughtChunk
	// - upd.Plan / upd.AvailableCommandsUpdate / upd.CurrentModeUpdate

	return out
}

func acpAgentMessageChunkToEv(upd *acp.SessionUpdateAgentMessageChunk, out []events.Event) []events.Event {
	if upd.Content.Text == nil {
		return out
	}

	text := upd.Content.Text.Text
	if text != "" {
		out = append(out, events.AssistantChunkEvent{At: time.Now(), Round: 0, Text: text})
	}

	return out
}

func acpToolCallToEv(tc *acp.SessionUpdateToolCall, out []events.Event) []events.Event {
	out = append(out, events.ToolCallStartEvent{
		At:      time.Now(),
		Round:   0, // Round info not available from ACP notification
		CallID:  string(tc.ToolCallId),
		Name:    tc.Title,
		Preview: tc.Title,
	})
	return out
}

func acpUpdateToolCallUpdateToEv(tcu *acp.SessionUpdateToolCallUpdate, out []events.Event) []events.Event {
	if tcu.Status == nil {
		return out
	}
	if *tcu.Status != acp.ToolCallStatusCompleted && *tcu.Status != acp.ToolCallStatusFailed {
		return out
	}

	var output string
	for _, content := range tcu.Content {
		if content.Content != nil && content.Content.Content.Text != nil {
			output += content.Content.Content.Text.Text
		}
	}

	out = append(out, events.ToolResultEvent{
		At:       time.Now(),
		Round:    0,
		CallID:   string(tcu.ToolCallId),
		Duration: 0, // Duration not tracked in ACP notification
		Summary:  "",
		Metrics:  nil,
		Output:   output,
		Success:  *tcu.Status == acp.ToolCallStatusCompleted,
		Name:     "",
	})

	return out
}
