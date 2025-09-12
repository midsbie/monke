package llm

import (
	"github.com/midsbie/monke/internal/llm/tools"
	"github.com/midsbie/monke/internal/workspace"
)

// NewToolRegistry creates a new tool registry with all tools registered
// and injected with the current workspace sandbox.
func NewToolRegistry(ws *workspace.Workspace) (*tools.Registry, error) {
	registry := tools.NewRegistry()

	// Register all tool implementations with workspace injection
	registry.Register(&tools.ApplyPatchTool{WS: ws})
	registry.Register(&tools.EmitAssumptionsTool{})
	registry.Register(&tools.EmitTodoListTool{})
	registry.Register(&tools.ExplainCodeTool{})
	registry.Register(&tools.FindFilesTool{WS: ws})
	registry.Register(&tools.GrepRepoTool{WS: ws})
	registry.Register(&tools.ListDirTool{WS: ws})
	registry.Register(&tools.ReadFileTool{WS: ws})
	registry.Register(&tools.RequestUserInputTool{})
	registry.Register(&tools.RunCommandTool{WS: ws})
	registry.Register(&tools.SignalDoneTool{})
	registry.Register(&tools.WriteFileTool{WS: ws})

	return registry, nil
}
