package mappings

import (
	"encoding/json"

	"log/slog"

	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

// EventToACPUpdate maps internal events to ACP SessionUpdate for transport.
// Returns nil if there is no meaningful ACP update for the event.
// Token usage metadata is preserved in event.Meta when present.
func EventToACPUpdate(ev events.Transportable) (*acp.SessionUpdate, any) {
	switch e := ev.(type) {
	case events.AssistantChunkEvent:
		// Skip empty chunks with no metadata
		if e.Text == "" && e.Meta == nil {
			return nil, nil
		}
		upd := acp.UpdateAgentMessageText(e.Text)
		return &upd, e.Meta

	case events.ToolCallStartEvent:
		upd := acp.StartToolCall(acp.ToolCallId(e.CallID), func() string {
			if e.Name == "" {
				return e.PermissionText
			}
			return e.Name
		}(), acp.WithStartContent(ACPToolCallTextBlockContent(e.PermissionText)))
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
		// Preserve display mode as tool-local metadata so downstream clients (including
		// Monke TUI) can render tool output appropriately.
		if upd.ToolCallUpdate != nil {
			upd.ToolCallUpdate.Meta = map[string]any{
				"display_mode": e.DisplayMode.String(),
			}
		}
		return &upd, nil

	default:
		return nil, nil
	}
}

// ACPNotificationToAgentEvents maps an ACP session notification into domain events.
// Uses explicit field checks on the SessionUpdate variants (no reflection/JSON).
// Token usage metadata is extracted from n.Meta when present.
func ACPNotificationToAgentEvents(n acp.SessionNotification) []events.Event {
	var upd *acp.SessionUpdate
	switch u := any(n.Update).(type) {
	case acp.SessionUpdate:
		upd = &u
	case *acp.SessionUpdate:
		upd = u
	default:
		slog.Error("Unknown ACP session notification update type",
			"session_notification", n)
		return nil
	}

	var out []events.Event

	if upd.AgentMessageChunk != nil {
		out = acpAgentMessageChunkToEv(upd.AgentMessageChunk, n.Meta, out)
	}

	if upd.ToolCall != nil {
		out = acpToolCallToEv(upd.ToolCall, out)
	}

	if upd.ToolCallUpdate != nil {
		out = acpUpdateToolCallUpdateToEv(upd.ToolCallUpdate, out)
	}

	return out
}

func acpAgentMessageChunkToEv(upd *acp.SessionUpdateAgentMessageChunk, meta any, out []events.Event) []events.Event {
	if upd.Content.Text == nil {
		return out
	}

	// Extract usage from meta if present
	var usage *types.TokenUsage
	if meta != nil {
		if m := extractAssistantMeta(meta); m != nil && m.Usage != nil {
			usage = m.Usage
		}
	}

	text := upd.Content.Text.Text
	if text == "" && usage == nil {
		// Ignore completely empty chunks with no usage metadata.
		return out
	}

	return append(out, events.NewAssistantChunk(text, usage))
}

func acpToolCallToEv(tc *acp.SessionUpdateToolCall, out []events.Event) []events.Event {
	permissionText := ExtractToolCallTextContent(tc.Content)
	return append(out, events.NewToolCallStart(string(tc.ToolCallId), tc.Title, permissionText))
}

func acpUpdateToolCallUpdateToEv(tcu *acp.SessionUpdateToolCallUpdate, out []events.Event) []events.Event {
	if tcu.Status == nil {
		return out
	} else if *tcu.Status != acp.ToolCallStatusCompleted && *tcu.Status != acp.ToolCallStatusFailed {
		return out
	}

	var name string
	if tcu.Title != nil {
		name = *tcu.Title
	}

	output := ExtractToolCallTextContent(tcu.Content)
	success := *tcu.Status == acp.ToolCallStatusCompleted

	return append(out, events.NewToolResult(
		string(tcu.ToolCallId), // callID
		name,
		output,
		"",                       // summary
		nil,                      // metrics
		types.ContentFormatPlain, // format
		success,
		toolDisplayModeFromMeta(tcu.Meta),
	))
}

// toolDisplayModeFromMeta decodes a ToolDisplayMode hint from an ACP meta payload.
// Unknown or missing values default to ToolDisplayFull so behavior remains safe.
func toolDisplayModeFromMeta(meta any) types.ToolDisplayMode {
	if meta == nil {
		return types.ToolDisplayFull
	}

	m, ok := meta.(map[string]any)
	if !ok {
		return types.ToolDisplayFull
	}

	raw, ok := m["display_mode"].(string)
	if !ok {
		return types.ToolDisplayFull
	}

	return types.ToolDisplayModeFromString(raw)
}

// extractAssistantMeta attempts to decode any meta payload into an AssistantMeta.
// It accepts values already typed as AssistantMeta/TokenUsage or generic JSON-like forms.
// Returns the meta or nil otherwise.
func extractAssistantMeta(meta any) *events.AssistantMeta {
	switch v := meta.(type) {
	case nil:
		return nil

	case *events.AssistantMeta:
		if v != nil {
			return v
		}
		return nil

	case events.AssistantMeta:
		return &v

	case map[string]any:
		b, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		return unmarshalAssistantMetaBytes(b)

	case json.RawMessage:
		return unmarshalAssistantMetaBytes(v)

	case []byte:
		return unmarshalAssistantMetaBytes(json.RawMessage(v))

	default:
		return nil
	}
}

func unmarshalAssistantMetaBytes(b []byte) *events.AssistantMeta {
	var am events.AssistantMeta
	if err := json.Unmarshal(b, &am); err == nil && am.Usage != nil {
		return &am
	}
	return nil
}

// ACPToolCallTextBlockContent builds a text content block slice for ToolCall updates.
func ACPToolCallTextBlockContent(blocks ...string) []acp.ToolCallContent {
	content := []acp.ToolCallContent{}
	for _, b := range blocks {
		if b != "" {
			content = append(content, acp.ToolContent(acp.TextBlock(b)))
		}
	}
	return content
}

func ExtractToolCallTextContent(tcc []acp.ToolCallContent) string {
	output := ""
	for _, content := range tcc {
		if content.Content != nil && content.Content.Content.Text != nil {
			output += content.Content.Content.Text.Text
		}
	}
	return output
}
