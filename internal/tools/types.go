package tools

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
)

// ToolResult is the interface returned by tool executions.
type ToolResult interface{ toolResult() }

// ExecutionContext carries optional, read-only execution context for tools
// that need broader awareness of the conversation or environment.
type ExecutionContext struct {
	// Messages is the full, assembled conversation context up to the tool call,
	// including system/user/assistant/tool messages. It is constructed and owned
	// by the agent; tools must treat it as immutable.
	Messages []*schema.Message
}

// ToolSuccess represents a successful tool execution.
type ToolSuccess struct {
	Summary       string
	Content       string
	IsTerminating bool
	Usage         *types.TokenUsage
	Metrics       map[string]int

	// DisplayMode controls how the tool output should be rendered in the UI.
	// The transcript always records full Content; DisplayMode is advisory.
	DisplayMode types.ToolDisplayMode
}

func (ToolSuccess) toolResult() {}

// ToolFailure represents a failed tool execution
type ToolFailure struct {
	Err            error
	PartialContent string
	Summary        string
}

func (ToolFailure) toolResult() {}

// Error returns the error from ToolFailure (implements error for convenience)
func (f ToolFailure) Error() string { return f.Err.Error() }

// ToolDescription captures a pre-execution, user-facing description of a tool
// invocation. It is used for authorization prompts, pending tool entries and
// protocol mappings. It describes what the tool intends to do, not the result.
type ToolDescription struct {
	Title     string
	Kind      types.ToolKind
	Preview   string
	Locations []types.ToolLocation

	// NOTE: ToolDescription is intentionally pre-execution metadata describing
	// what the tool intends to do. It is the single structured source of truth
	// for authorization prompts, logging and protocol mappings.
}

// Provider defines the interface that all tools must implement
type Provider interface {
	// ToolInfo returns the schema information for this tool
	ToolInfo() *schema.ToolInfo

	// Name returns the unique name of the tool (e.g., "LIST_DIR")
	Name() string
	// Short, user-facing name (e.g., "Read file").
	HumanName() string
	// IsInternal indicates whether this is an internal tool.
	IsInternal() bool
	// IsSafe indicates whether this tool is safe to run in non-sandboxed environments.
	IsSafe() bool
	// Describe returns a structured, human-readable description of what this
	// specific invocation will do. It must be side-effect free and fast, and is
	// used for authorization prompts, logging and protocol mappings.
	Describe(args *Args) (*ToolDescription, error)
	// Run executes the tool with the provided arguments.
	Run(ctx context.Context, args *Args) ToolResult
}

// SubjectProvider is an optional interface that a Provider can implement to
// expose a fine-grained subject variant for authorization/remembering logic.
// Returning ok=false signals that no subject variant is available and the
// authorizer should treat the call as NoSubject (tool-level only).
type SubjectProvider interface {
	SubjectVariant(args *Args) (variant string, ok bool)
}

// ContextualProvider is an optional interface a Provider can implement when it
// needs access to a broader execution context (for example, the full
// conversation transcript). When implemented, the agent may call
// RunWithContext with an ExecutionContext instead of Run.
type ContextualProvider interface {
	Provider
	RunWithContext(ctx context.Context, args *Args, execCtx *ExecutionContext) ToolResult
}
