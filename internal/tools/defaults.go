package tools

import (
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/workspace"
)

// NewDefaultRegistry creates a new tool registry with all default tools registered
// and injected with the current workspace sandbox.
func NewDefaultRegistry(ws *workspace.Workspace, reasoningClient modelclient.ModelClient) (*Registry, error) {
	registry := NewRegistry()

	// Register all tool implementations with workspace injection
	registry.Register(NewEditFileTool(ws))
	registry.Register(NewCreateFileTool(ws))
	registry.Register(NewFindFilesTool(ws))
	registry.Register(NewGrepRepoTool(ws))
	registry.Register(NewListDirTool(ws))
	registry.Register(NewReadFileTool(ws))
	registry.Register(NewRunCommandTool(ws))

	if reasoningClient != nil {
		registry.Register(NewThinkTool(reasoningClient))
	}

	// The following tools are deliberately disabled.
	//
	// - Rarely used correctly and concept of "planning" may overlap with use of THINK tool for
	//   reasoning
	// registry.Register(NewPlannerTool())

	// - Was never observed being used
	// registry.Register(NewRequestUserInputTool())

	return registry, nil
}
