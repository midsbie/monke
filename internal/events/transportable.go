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
	At             time.Time
	CallID         string // Correlation ID for this tool call
	Name           string // Tool name (e.g., "bash")
	PermissionText string // Human-readable command preview
}

func (ToolAuthRequestEvent) event()         {}
func (ToolAuthRequestEvent) transportable() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e ToolAuthRequestEvent) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("call_id", e.CallID),
		slog.String("name", e.Name),
		slog.String("permission", utf8util.Ellipsis(e.PermissionText, 120)),
	)
}

// NewToolAuthRequest constructs a ToolAuthRequestEvent.
func NewToolAuthRequest(callID, name, permissionText string) ToolAuthRequestEvent {
	return ToolAuthRequestEvent{At: time.Now(), CallID: callID, Name: name, PermissionText: permissionText}
}

// ToolCallStartEvent signals that a tool call is about to be executed.
type ToolCallStartEvent struct {
	At             time.Time
	CallID         string
	Name           string
	PermissionText string
}

func (ToolCallStartEvent) event()         {}
func (ToolCallStartEvent) transportable() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e ToolCallStartEvent) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("call_id", e.CallID),
		slog.String("name", e.Name),
		slog.String("permission", utf8util.Ellipsis(e.PermissionText, 120)),
	)
}

// NewToolCallStart constructs a ToolCallStartEvent.
func NewToolCallStart(callID, name, permissionText string) ToolCallStartEvent {
	return ToolCallStartEvent{At: time.Now(), CallID: callID, Name: name, PermissionText: permissionText}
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
	Duration    time.Duration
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
		slog.Duration("duration", e.Duration),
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
	return slog.GroupValue(attrs...)
}

// NewToolResult constructs a ToolResultEvent.
func NewToolResult(callID, name string, output string, dur time.Duration, summary string, metrics map[string]int, format types.ContentFormat, success bool, displayMode types.ToolDisplayMode) ToolResultEvent {
	if displayMode == 0 {
		displayMode = types.ToolDisplayFull
	}
	return ToolResultEvent{
		At:          time.Now(),
		CallID:      callID,
		Name:        name,
		Output:      output,
		Duration:    dur,
		Summary:     summary,
		Metrics:     metrics,
		Format:      format,
		Success:     success,
		DisplayMode: displayMode,
	}
}
