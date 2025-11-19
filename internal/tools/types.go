package tools

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
)

// ToolResult is the interface returned by tool executions
type ToolResult interface{ toolResult() }

// ToolSuccess represents a successful tool execution
type ToolSuccess struct {
	Content       string
	IsTerminating bool
	Summary       string
	Usage         *types.TokenUsage
	Metrics       map[string]int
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

	// PermissionText returns a human-readable description of what the tool will do
	// for authorization prompts. Must be side-effect free and fast.
	PermissionText(args *Args) (string, error)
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
