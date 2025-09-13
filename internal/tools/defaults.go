package tools

import (
	"github.com/midsbie/monke/internal/workspace"
)

// NewDefaultRegistry creates a new tool registry with all default tools registered
// and injected with the current workspace sandbox.
func NewDefaultRegistry(ws *workspace.Workspace) (*Registry, error) {
	registry := NewRegistry()

	// Register all tool implementations with workspace injection
	registry.Register(&ApplyPatchTool{WS: ws})
	registry.Register(&EmitAssumptionsTool{})
	registry.Register(&EmitTodoListTool{})
	registry.Register(&FindFilesTool{WS: ws})
	registry.Register(&GrepRepoTool{WS: ws})
	registry.Register(&ListDirTool{WS: ws})
	registry.Register(&ReadFileTool{WS: ws})
	registry.Register(&RequestUserInputTool{})
	registry.Register(&RunCommandTool{WS: ws})
	registry.Register(&SignalDoneTool{})
	registry.Register(&WriteFileTool{WS: ws})

	return registry, nil
}