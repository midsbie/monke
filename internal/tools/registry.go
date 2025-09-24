package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

// ToolResult represents the output of a tool execution
type ToolResult struct {
	// Content is the main result content to return to the LLM
	Content string
	// IsTerminating indicates whether this tool result should end the reasoning chain
	IsTerminating bool
	// Error indicates if the tool execution failed
	Error error
}

// ToolProvider defines the interface that all tools must implement
type ToolProvider interface {
	// ToolInfo returns the schema information for this tool
	ToolInfo() *schema.ToolInfo

	// IsInternal indicates whether this is an internal tool.
	// Internal tools do not require explicit user authorization to run.
	IsInternal() bool

	// Short, user-facing name (e.g., "List directory").
	HumanName() string

	// Preview generates a dry-run description for the provided args.
	// Must not have side effects. May validate args and return an error.
	Preview(ctx context.Context, args *Args) (string, error)

	// Run executes the tool with the provided arguments
	// args wraps the parsed JSON Arguments from the FunctionCall
	Run(ctx context.Context, args *Args) *ToolResult
}

// Registry manages a collection of tool providers
type Registry struct {
	providers map[string]ToolProvider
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
	tools := make([]*schema.ToolInfo, 0, len(r.providers))
	for _, provider := range r.providers {
		tools = append(tools, provider.ToolInfo())
	}
	return tools
}

// GetProvider returns a tool provider by name
func (r *Registry) GetProvider(name string) (ToolProvider, bool) {
	provider, exists := r.providers[name]
	return provider, exists
}

func (r *Registry) PreviewToolCall(ctx context.Context, toolCall schema.ToolCall) (string, error) {
	provider, exists := r.GetProvider(toolCall.Function.Name)
	if !exists {
		return "", fmt.Errorf("unknown tool: %s", toolCall.Function.Name)
	}

	argsMap, err := parseArguments(toolCall.Function.Arguments)
	if err != nil {
		return "", fmt.Errorf("failed to parse tool arguments: %w", err)
	}

	return provider.Preview(ctx, NewArgs(argsMap))
}

// ExecuteToolCall executes a single tool call and returns the result
func (r *Registry) ExecuteToolCall(ctx context.Context, toolCall schema.ToolCall) *ToolResult {
	provider, exists := r.GetProvider(toolCall.Function.Name)
	if !exists {
		return &ToolResult{
			Error: fmt.Errorf("unknown tool: %s", toolCall.Function.Name),
		}
	}

	// Parse JSON arguments into map
	argsMap, err := parseArguments(toolCall.Function.Arguments)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to parse tool arguments: %w", err),
		}
	}

	// Create Args wrapper
	args := NewArgs(argsMap)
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
