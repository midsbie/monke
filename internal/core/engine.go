package core

import (
	"context"
	"fmt"

	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/rs/zerolog/log"
)

// engine implements the Engine interface
type engine struct {
	modelClient  modelclient.ModelClient
	toolRegistry *tools.Registry
	promptLoader *prompts.Loader
}

// EngineConfig holds configuration for creating an engine
type EngineConfig struct {
	ModelClient  modelclient.ModelClient
	ToolRegistry *tools.Registry
	PromptLoader *prompts.Loader
}

// NewEngine creates a new engine instance
func NewEngine(cfg *EngineConfig) (Engine, error) {
	if cfg.ModelClient == nil {
		return nil, fmt.Errorf("model client is required")
	}
	if cfg.ToolRegistry == nil {
		return nil, fmt.Errorf("tool registry is required")
	}
	if cfg.PromptLoader == nil {
		return nil, fmt.Errorf("prompt loader is required")
	}

	return &engine{
		modelClient:  cfg.ModelClient,
		toolRegistry: cfg.ToolRegistry,
		promptLoader: cfg.PromptLoader,
	}, nil
}

func (e *engine) StartSession(ctx context.Context, cfg SessionConfig, auth Authorizer) (Session, error) {
	sessionID := generateSessionID()
	log.Info().Str("session_id", sessionID).Msg("Creating new session")

	// Create a new transcript store for this session
	store := chat.NewInMemoryStore()

	// Create agent configuration
	agentCfg := &agent.Config{
		MaxRounds: cfg.MaxRounds,
		Timeout:   cfg.Timeout,
	}

	// Create agent instance for this session
	ag, err := agent.NewAgent(e.modelClient, e.toolRegistry, e.promptLoader, store, agentCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create agent: %w", err)
	}

	// Create session
	sess := newSession(ctx, sessionID, ag, auth)

	log.Info().
		Str("session_id", sessionID).
		Int("max_rounds", cfg.MaxRounds).
		Dur("timeout", cfg.Timeout).
		Msg("Session created successfully")

	return sess, nil
}

// NewEngineFromDefaults creates an engine with default configuration
// This is a convenience function for setting up the engine with standard components
func NewEngineFromDefaults(apiKey string, promptsDir string, ws *workspace.Workspace) (Engine, error) {
	// Create prompt loader
	promptLoader := prompts.NewLoader(promptsDir)
	if promptsDir != "" {
		log.Info().Str("prompts.dir", promptsDir).Msg("Using custom prompts directory")
	} else {
		log.Info().Msg("Using embedded prompts only")
	}

	// Create model client
	modelClient, err := modelclient.NewDeepSeekClient(&config.ProviderConfig{
		APIKey: apiKey,
		Model:  "deepseek-chat",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create model client: %w", err)
	}

	// Create tool registry
	toolRegistry, err := tools.NewDefaultRegistry(ws)
	if err != nil {
		return nil, fmt.Errorf("failed to create tool registry: %w", err)
	}

	return NewEngine(&EngineConfig{
		ModelClient:  modelClient,
		ToolRegistry: toolRegistry,
		PromptLoader: promptLoader,
	})
}
