package llm

import (
	"github.com/midsbie/monke/internal/llm/tools"
)

// NewToolRegistry creates a new tool registry with all tools registered
// This can be used for tool execution
func NewToolRegistry() (*tools.Registry, error) {
	registry := tools.NewRegistry()

	// Register all tool implementations
	registry.Register(&tools.ListDirTool{})
	registry.Register(&tools.ReadFileTool{})
	registry.Register(&tools.FindFilesTool{})
	registry.Register(&tools.GrepRepoTool{})
	registry.Register(&tools.ExplainCodeTool{})
	registry.Register(&tools.RunCommandTool{})
	registry.Register(&tools.RequestUserInputTool{})
	registry.Register(&tools.EmitAssumptionsTool{})
	registry.Register(&tools.EmitTodoListTool{})
	registry.Register(&tools.ApplyPatchTool{})
	registry.Register(&tools.WriteFileTool{})
	registry.Register(&tools.SignalDoneTool{})

	return registry, nil
}
