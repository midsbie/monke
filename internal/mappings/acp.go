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
		opts := []acp.ToolCallStartOpt{acp.WithStartContent(ACPToolCallTextBlockContent(e.Preview))}
		if kind := ACPToolKindFromType(e.Kind); kind != nil {
			opts = append(opts, acp.WithStartKind(*kind))
		}
		if locs := ACPToolLocationsFromType(e.Locations); len(locs) > 0 {
			opts = append(opts, acp.WithStartLocations(locs))
		}

		title := e.Name
		if title == "" {
			title = e.CallID
		}

		upd := acp.StartToolCall(acp.ToolCallId(e.CallID), title, opts...)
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
			meta := map[string]any{
				"display_mode": e.DisplayMode.String(),
			}
			if e.Auth != nil {
				auth := map[string]any{
					"decision": int(e.Auth.Decision),
					"remember": e.Auth.Remember,
				}
				if e.Auth.Source != events.ToolAuthSourceUnknown {
					auth["source"] = int(e.Auth.Source)
				}
				meta["auth"] = auth
			}
			upd.ToolCallUpdate.Meta = meta
		}
		return &upd, nil

	default:
		return nil, nil
	}
}

// ACPToolKindFromType maps an internal ToolKind into an ACP ToolKind. Unknown
// or empty kinds return nil so callers can omit the field.
func ACPToolKindFromType(k types.ToolKind) *acp.ToolKind {
	switch k {
	case types.ToolKindRead:
		v := acp.ToolKindRead
		return &v
	case types.ToolKindEdit:
		v := acp.ToolKindEdit
		return &v
	case types.ToolKindSearch:
		v := acp.ToolKindSearch
		return &v
	case types.ToolKindExecute:
		v := acp.ToolKindExecute
		return &v
	case types.ToolKindThink:
		v := acp.ToolKindThink
		return &v
	default:
		return nil
	}
}

// ACPToolLocationsFromType maps internal ToolLocation values into ACP
// ToolCallLocation values. Entries with empty paths are dropped. Returns nil
// when there are no usable locations.
func ACPToolLocationsFromType(locs []types.ToolLocation) []acp.ToolCallLocation {
	if len(locs) == 0 {
		return nil
	}

	out := make([]acp.ToolCallLocation, 0, len(locs))
	for _, loc := range locs {
		if loc.Path == "" {
			continue
		}

		acpLoc := acp.ToolCallLocation{
			Path: loc.Path,
		}
		if loc.Line > 0 {
			line := loc.Line
			acpLoc.Line = &line
		}

		out = append(out, acpLoc)
	}

	if len(out) == 0 {
		return nil
	}
	return out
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
	preview := ExtractToolCallTextContent(tc.Content)
	var kind types.ToolKind
	if tc.Kind != "" {
		switch tc.Kind {
		case acp.ToolKindRead:
			kind = types.ToolKindRead
		case acp.ToolKindEdit:
			kind = types.ToolKindEdit
		case acp.ToolKindSearch:
			kind = types.ToolKindSearch
		case acp.ToolKindExecute:
			kind = types.ToolKindExecute
		case acp.ToolKindThink:
			kind = types.ToolKindThink
		default:
			kind = ""
		}
	}

	locations := make([]types.ToolLocation, 0, len(tc.Locations))
	for _, loc := range tc.Locations {
		if loc.Path == "" {
			continue
		}
		l := types.ToolLocation{Path: loc.Path}
		if loc.Line != nil && *loc.Line > 0 {
			l.Line = *loc.Line
		}
		locations = append(locations, l)
	}

	return append(out, events.NewToolCallStart(string(tc.ToolCallId), tc.Title, preview, kind, locations))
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

	ev := events.NewToolResult(
		string(tcu.ToolCallId), // callID
		name,
		output,
		"",                       // summary
		nil,                      // metrics
		types.ContentFormatPlain, // format
		success,
		toolDisplayModeFromMeta(tcu.Meta),
	)

	if auth := toolAuthMetaFromMeta(tcu.Meta); auth != nil {
		ev.Auth = auth
	}

	return append(out, ev)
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

func toolAuthMetaFromMeta(meta any) *events.ToolAuthMeta {
	if meta == nil {
		return nil
	}

	m, ok := meta.(map[string]any)
	if !ok {
		return nil
	}

	raw, ok := m["auth"].(map[string]any)
	if !ok {
		return nil
	}

	var decision events.ToolAuthDecision
	var source events.ToolAuthSource
	if v, ok := raw["decision"]; ok {
		switch d := v.(type) {
		case int:
			decision = events.ToolAuthDecision(d)
		case int32:
			decision = events.ToolAuthDecision(d)
		case int64:
			decision = events.ToolAuthDecision(d)
		case float64:
			decision = events.ToolAuthDecision(int(d))
		default:
			decision = events.ToolAuthDecisionUnknown
		}
	}

	if v, ok := raw["source"]; ok {
		switch s := v.(type) {
		case int:
			source = events.ToolAuthSource(s)
		case int32:
			source = events.ToolAuthSource(s)
		case int64:
			source = events.ToolAuthSource(s)
		case float64:
			source = events.ToolAuthSource(int(s))
		default:
			source = events.ToolAuthSourceUnknown
		}
	}

	remember, _ := raw["remember"].(bool)

	// If both fields are zero/false, treat as absent.
	if decision == events.ToolAuthDecisionUnknown && !remember && source == events.ToolAuthSourceUnknown {
		return nil
	}

	return &events.ToolAuthMeta{
		Decision: decision,
		Remember: remember,
		Source:   source,
	}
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
