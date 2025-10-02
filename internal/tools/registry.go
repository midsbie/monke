package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

// ToolResult is the interface returned by tool executions
type ToolResult interface {
	toolResult() // private marker method to seal the interface
}

// ToolSuccess represents a successful tool execution
type ToolSuccess struct {
	// Content is the result content to return to the LLM
	Content string
	// IsTerminating indicates whether this result should end the reasoning chain
	IsTerminating bool
	// Summary is a short, human-facing single-line status
	Summary string
	// Metrics are small numeric facts for UI (e.g., "hits", "lines", "entries")
	Metrics map[string]int
}

func (ToolSuccess) toolResult() {}

// ToolFailure represents a failed tool execution
type ToolFailure struct {
	// Err is the error that occurred during execution
	Err error
	// PartialContent may contain partial results before the error (optional)
	PartialContent string
	// Summary short reason for the failure (one line)
	Summary string
}

func (ToolFailure) toolResult() {}

// Error returns the error from ToolFailure (implements error interface for convenience)
func (f ToolFailure) Error() string {
	return f.Err.Error()
}

// ToolProvider defines the interface that all tools must implement
type ToolProvider interface {
	// ToolInfo returns the schema information for this tool
	ToolInfo() *schema.ToolInfo

	// Name returns the unique name of the tool (e.g., "LIST_DIR")
	Name() string

	// Short, user-facing name (e.g., "List directory").
	HumanName() string

	// IsInternal indicates whether this is an internal tool.
	// Internal tools do not require explicit user authorization to run.
	IsInternal() bool

	// IsSafe indicates whether this tool is safe to run in non-sandboxed environments.
	IsSafe() bool

	// Preview generates a dry-run description for the provided args.
	// Must not have side effects. May validate args and return an error.
	Preview(ctx context.Context, args *Args) (string, error)

	// Run executes the tool with the provided arguments
	// args wraps the parsed JSON Arguments from the FunctionCall
	Run(ctx context.Context, args *Args) ToolResult
}

// Registry manages a collection of tool providers
type Registry struct {
	providers map[string]ToolProvider
	cache     []*schema.ToolInfo
}

// NewRegistry creates a new tool registry
func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]ToolProvider),
	}
}

// Register adds a tool provider to the registry
func (r *Registry) Register(provider ToolProvider) {
	toolInfo := provider.ToolInfo()
	r.providers[toolInfo.Name] = provider
}

// ToolInfos returns all registered tool schemas
func (r *Registry) ToolInfos() []*schema.ToolInfo {
	if r.cache != nil {
		return r.cache
	}

	tools := make([]*schema.ToolInfo, 0, len(r.providers))
	for _, provider := range r.providers {
		tools = append(tools, provider.ToolInfo())
	}

	r.cache = tools
	return tools
}

// GetProvider returns a tool provider by name
func (r *Registry) GetProvider(name string) (ToolProvider, bool) {
	provider, exists := r.providers[name]
	return provider, exists
}

func (r *Registry) PrepareToolCall(toolCall schema.ToolCall) (ToolProvider, *Args, error) {
	provider, exists := r.GetProvider(toolCall.Function.Name)
	if !exists {
		return nil, nil, fmt.Errorf("unknown tool: %s", toolCall.Function.Name)
	}

	// Parse JSON arguments into map
	argsMap, err := parseArguments(toolCall.Function.Arguments)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse tool arguments: %w", err)
	}

	return provider, NewArgs(argsMap), nil
}

// ExecuteToolCall executes a single tool call and returns the result
func (r *Registry) ExecuteToolCall(ctx context.Context, toolCall schema.ToolCall) ToolResult {
	provider, args, err := r.PrepareToolCall(toolCall)
	if err != nil {
		return ToolFailure{Err: err}
	}

	return provider.Run(ctx, args)
}

// parseArguments converts JSON string arguments to a map
func parseArguments(argsJSON string) (map[string]any, error) {
	if argsJSON == "" {
		return make(map[string]any), nil
	}

	var args map[string]any
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return nil, err
	}

	return args, nil
}
