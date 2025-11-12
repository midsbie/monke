package tools

import (
	"github.com/midsbie/monke/internal/workspace"
)

// NewDefaultRegistry creates a new tool registry with all default tools registered
// and injected with the current workspace sandbox.
func NewDefaultRegistry(ws *workspace.Workspace) (*Registry, error) {
	registry := NewRegistry()

	// Register all tool implementations with workspace injection
	registry.Register(NewEditFileTool(ws))
	registry.Register(NewCreateFileTool(ws))
	registry.Register(NewFindFilesTool(ws))
	registry.Register(NewGrepRepoTool(ws))
	registry.Register(NewListDirTool(ws))
	registry.Register(NewReadFileTool(ws))
	registry.Register(NewRunCommandTool(ws))

	// Disabled as I have never personally witnessed the LLM using this tool.
	// registry.Register(NewRequestUserInputTool())

	// Disabled since usage of the planner tool by current gen of LLMs is hit and miss at best.
	// Might as well release context for truly useful tools.
	// registry.Register(NewPlannerTool())

	return registry, nil
}
