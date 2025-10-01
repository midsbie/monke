package tools

import (
	"github.com/midsbie/monke/internal/workspace"
)

// NewDefaultRegistry creates a new tool registry with all default tools registered
// and injected with the current workspace sandbox.
func NewDefaultRegistry(ws *workspace.Workspace) (*Registry, error) {
	registry := NewRegistry()

	// Register all tool implementations with workspace injection
	registry.Register(&EditFileTool{WS: ws})
	registry.Register(&CreateFileTool{WS: ws})
	registry.Register(&FindFilesTool{WS: ws})
	registry.Register(&GrepRepoTool{WS: ws})
	registry.Register(&ListDirTool{WS: ws})
	registry.Register(&ReadFileTool{WS: ws})
	registry.Register(&RunCommandTool{WS: ws})

	registry.Register(&RequestUserInputTool{})
	// This tool may not be necesary
	// registry.Register(&SignalDoneTool{})
	registry.Register(&PlannerTool{})

	return registry, nil
}
