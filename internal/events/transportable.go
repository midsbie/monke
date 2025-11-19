package events

import (
	"time"

	"github.com/midsbie/monke/internal/types"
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

// NewToolCallStart constructs a ToolCallStartEvent.
func NewToolCallStart(callID, name, permissionText string) ToolCallStartEvent {
	return ToolCallStartEvent{At: time.Now(), CallID: callID, Name: name, PermissionText: permissionText}
}

// ToolResultEvent contains the result of a tool execution.
type ToolResultEvent struct {
	At       time.Time
	CallID   string
	Name     string
	Success  bool
	Output   string
	Summary  string
	Metrics  map[string]int
	Format   types.ContentFormat
	Duration time.Duration
}

func (ToolResultEvent) event()         {}
func (ToolResultEvent) transportable() {}

// NewToolResult constructs a ToolResultEvent.
func NewToolResult(callID, name string, output string, dur time.Duration, summary string, metrics map[string]int, format types.ContentFormat, success bool) ToolResultEvent {
	return ToolResultEvent{
		At:       time.Now(),
		CallID:   callID,
		Name:     name,
		Output:   output,
		Duration: dur,
		Summary:  summary,
		Metrics:  metrics,
		Format:   format,
		Success:  success,
	}
}
