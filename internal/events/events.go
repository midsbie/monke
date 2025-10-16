package events

import (
	"time"

	"github.com/midsbie/monke/internal/types"
)

// Event is a protocol-neutral event interface used across the app.
type Event interface{ event() }

// AssistantMeta carries optional metadata about assistant messages.
type AssistantMeta struct {
	Usage *types.TokenUsage
}

// SystemEvent is a UI-facing informational message (non-error).
type SystemEvent struct {
	At   time.Time
	Text string
}

func (SystemEvent) event() {}

// UserTextEvent represents a user-submitted text message.
type UserTextEvent struct {
	At    time.Time
	Round int
	Text  string
}

func (UserTextEvent) event() {}

// AssistantChunkEvent represents a chunk of assistant text output.
type AssistantChunkEvent struct {
	At    time.Time
	Round int
	Text  string
	Meta  *AssistantMeta
}

func (AssistantChunkEvent) event() {}

// AssistantDoneEvent signals the end of an assistant message. Meta may carry usage.
type AssistantDoneEvent struct {
	At    time.Time
	Round int
	Meta  *AssistantMeta
}

func (AssistantDoneEvent) event() {}

// ToolAuthRequestEvent signals that a tool requires user authorization.
type ToolAuthRequestEvent struct {
	At      time.Time
	Round   int
	CallID  string // Correlation ID for this tool call
	Name    string // Tool name (e.g., "bash")
	Preview string // Human-readable command preview
}

func (ToolAuthRequestEvent) event() {}

// ToolCallStartEvent signals that a tool call is about to be executed.
type ToolCallStartEvent struct {
	At      time.Time
	Round   int
	CallID  string
	Name    string
	Preview string
}

func (ToolCallStartEvent) event() {}

// ToolResultEvent contains the result of a tool execution.
type ToolResultEvent struct {
	At       time.Time
	Round    int
	CallID   string
	Name     string
	Success  bool
	Output   string
	Summary  string
	Metrics  map[string]int
	Duration time.Duration
}

func (ToolResultEvent) event() {}

// UsageUpdateEvent provides cumulative token usage.
type UsageUpdateEvent struct {
	At    time.Time
	Round int
	Usage types.TokenUsage
}

func (UsageUpdateEvent) event() {}

// TerminatedEvent signals that the reasoning chain has ended.
type TerminatedEvent struct {
	At         time.Time
	Round      int
	StopReason types.StopReason
}

func (TerminatedEvent) event() {}

// ErrorCode identifies the category of error for programmatic handling.
type ErrorCode string

const (
	// ErrorCodeModelGeneration indicates the LLM API call failed
	ErrorCodeModelGeneration ErrorCode = "model_generation"
	// ErrorCodeContextAssembly indicates transcript validation/assembly failed
	ErrorCodeContextAssembly ErrorCode = "context_assembly"
	// ErrorCodeStoreWrite indicates transcript store write failed
	ErrorCodeStoreWrite ErrorCode = "store_write"
	// ErrorCodeUnknown indicates an unclassified error
	ErrorCodeUnknown ErrorCode = "unknown"
)

// ErrorEvent signals that an error occurred.
// Events carry structured error information (code, message, details)
// rather than concrete error interfaces. Concrete errors are logged
// internally before emission.
type ErrorEvent struct {
	At      time.Time
	Round   int
	Code    ErrorCode
	Message string
	Details map[string]string // Optional contextual key-value pairs
}

func (ErrorEvent) event() {}
