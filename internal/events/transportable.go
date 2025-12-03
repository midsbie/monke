package events

import (
	"log/slog"
	"time"

	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/utf8util"
)

type Transportable interface{ transportable() }

// AssistantMeta carries optional metadata about assistant messages.
type AssistantMeta struct {
	Usage *types.TokenUsage `json:"usage"`
}

// AssistantChunkEvent represents a chunk of assistant text output.
type AssistantChunkEvent struct {
	At   time.Time
	Text string
	Meta *AssistantMeta
}

func (AssistantChunkEvent) event()         {}
func (AssistantChunkEvent) transportable() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e AssistantChunkEvent) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("text", utf8util.Ellipsis(e.Text, 80)),
	}
	if e.Meta != nil && e.Meta.Usage != nil {
		u := e.Meta.Usage
		if u.Input > 0 || u.Output > 0 {
			attrs = append(attrs, slog.Any("usage", *u))
		}
	}
	return slog.GroupValue(attrs...)
}

// NewAssistantChunk constructs an AssistantChunkEvent at the current time.
// If usage is provided (non-zero values), it will be included in the Meta field.
func NewAssistantChunk(text string, usage *types.TokenUsage) AssistantChunkEvent {
	var meta *AssistantMeta
	if usage != nil {
		meta = &AssistantMeta{Usage: usage}
	}
	return AssistantChunkEvent{At: time.Now(), Text: text, Meta: meta}
}

// ToolAuthRequestEvent signals that a tool requires user authorization.
type ToolAuthRequestEvent struct {
	At      time.Time
	CallID  string // Correlation ID for this tool call
	Name    string // Tool name (e.g., "bash")
	Preview string // Human-readable preview text
}

func (ToolAuthRequestEvent) event()         {}
func (ToolAuthRequestEvent) transportable() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e ToolAuthRequestEvent) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("call_id", e.CallID),
		slog.String("name", e.Name),
		slog.String("preview", utf8util.Ellipsis(e.Preview, 120)),
	)
}

// NewToolAuthRequest constructs a ToolAuthRequestEvent.
func NewToolAuthRequest(callID, name, preview string) ToolAuthRequestEvent {
	return ToolAuthRequestEvent{At: time.Now(), CallID: callID, Name: name, Preview: preview}
}

// ToolCallStartEvent signals that a tool call is about to be executed.
type ToolCallStartEvent struct {
	At      time.Time
	CallID  string
	Name    string
	Preview string
	// Kind is an optional high-level classification of the tool call intent.
	Kind types.ToolKind
	// Locations identifies workspace-relative locations the tool will operate on.
	Locations []types.ToolLocation
}

func (ToolCallStartEvent) event()         {}
func (ToolCallStartEvent) transportable() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e ToolCallStartEvent) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("call_id", e.CallID),
		slog.String("name", e.Name),
		slog.String("preview", utf8util.Ellipsis(e.Preview, 120)),
		slog.String("kind", string(e.Kind)),
		slog.Int("locations", len(e.Locations)),
	)
}

// NewToolCallStart constructs a ToolCallStartEvent.
func NewToolCallStart(callID, name, preview string, kind types.ToolKind, locations []types.ToolLocation) ToolCallStartEvent {
	return ToolCallStartEvent{
		At:        time.Now(),
		CallID:    callID,
		Name:      name,
		Preview:   preview,
		Kind:      kind,
		Locations: locations,
	}
}

// ToolAuthDecision describes the high-level outcome of authorization for a tool
// call when applicable. Unknown is the zero value.
type ToolAuthDecision uint8

const (
	ToolAuthDecisionUnknown ToolAuthDecision = iota
	ToolAuthDecisionApproved
	ToolAuthDecisionDenied
	ToolAuthDecisionDeniedPrepError
)

// ToolAuthSource describes where an authorization decision originated from.
// Unknown is the zero value.
type ToolAuthSource uint8

const (
	ToolAuthSourceUnknown ToolAuthSource = iota
	ToolAuthSourceUser
	ToolAuthSourcePolicy
	ToolAuthSourceRemembered
)

// ToolAuthMeta carries optional authorization metadata alongside a ToolResult.
// It is advisory and not required for basic rendering.
type ToolAuthMeta struct {
	Decision ToolAuthDecision `json:"decision"`
	Remember bool             `json:"remember"`
	Source   ToolAuthSource   `json:"source"`
}

// ToolResultEvent contains the result of a tool execution.
type ToolResultEvent struct {
	At      time.Time
	CallID  string
	Name    string
	Success bool
	Output  string
	Summary string
	Metrics map[string]int
	Format  types.ContentFormat
	// DisplayMode is advisory UI metadata; it does not affect transport.
	DisplayMode types.ToolDisplayMode

	// Auth is optional authorization metadata for this tool call, when the
	// result is directly tied to an authorization decision.
	Auth *ToolAuthMeta
}

func (ToolResultEvent) event()         {}
func (ToolResultEvent) transportable() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e ToolResultEvent) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("call_id", e.CallID),
		slog.String("name", e.Name),
		slog.Bool("success", e.Success),
		slog.String("output", utf8util.Ellipsis(e.Output, 120)),
	}
	if e.Summary != "" {
		attrs = append(attrs, slog.String("summary", e.Summary))
	}
	if e.Format != "" && e.Format != types.ContentFormatPlain {
		attrs = append(attrs, slog.String("format", string(e.Format)))
	}
	if e.DisplayMode != types.ToolDisplayFull {
		attrs = append(attrs, slog.Any("display_mode", e.DisplayMode))
	}
	if e.Auth != nil {
		attrs = append(attrs, slog.Any("auth", slog.GroupValue(
			slog.Int("decision", int(e.Auth.Decision)),
			slog.Bool("remember", e.Auth.Remember),
			slog.Int("source", int(e.Auth.Source)),
		)))
	}
	return slog.GroupValue(attrs...)
}

// NewToolResult constructs a ToolResultEvent.
func NewToolResult(callID, name string, output string, summary string, metrics map[string]int, format types.ContentFormat, success bool, displayMode types.ToolDisplayMode) ToolResultEvent {
	// Presently redundant since types.ToolDisplayFull eq 0, but safe-defaulting for
	// future-proofing.
	if displayMode == 0 {
		displayMode = types.ToolDisplayFull
	}

	return ToolResultEvent{
		At:          time.Now(),
		CallID:      callID,
		Name:        name,
		Output:      output,
		Summary:     summary,
		Metrics:     metrics,
		Format:      format,
		Success:     success,
		DisplayMode: displayMode,
	}
}
