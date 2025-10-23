package tools

import (
	"fmt"

	"github.com/cloudwego/eino/schema"
)

// Registry manages a collection of tool providers
type Registry struct {
	providers map[string]Provider
	cache     []*schema.ToolInfo
}

// NewRegistry creates a new tool registry
func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]Provider),
	}
}

// Register adds a tool provider to the registry
func (r *Registry) Register(provider Provider) {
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
func (r *Registry) GetProvider(name string) (Provider, bool) {
	provider, exists := r.providers[name]
	return provider, exists
}

// Bind resolves a schema.ToolCall into a typed Call with provider and parsed args.
func (r *Registry) Bind(toolCall schema.ToolCall) (*Call, error) {
	provider, exists := r.GetProvider(toolCall.Function.Name)
	if !exists {
		return nil, fmt.Errorf("unknown tool: %s", toolCall.Function.Name)
	}

	args, err := NewArgsFromJSON(toolCall.Function.Arguments)
	if err != nil {
		return nil, fmt.Errorf("failed to parse tool arguments: %w", err)
	}

	tc := toolCall
	return newCall(provider, args, &tc), nil
}
