package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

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
