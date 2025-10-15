package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	serveradapter "github.com/midsbie/monke/internal/adapters/acp/server"
	"github.com/midsbie/monke/internal/agent"
	appserver "github.com/midsbie/monke/internal/app/agent/server"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/acp/server"
	"github.com/rs/zerolog/log"
)

type daemon struct {
	promptsLoader *prompts.Loader
	ws            *workspace.Workspace
	store         *serveradapter.Store
	srv           *server.Server
}

func (d *daemon) Run() error {
	log.Info().Msg("Server starting")
	if err := d.srv.Run(); err != nil {
		return fmt.Errorf("server error: %w", err)
	}

	log.Info().Msg("Server stopped")
	return nil
}

func (d *daemon) Wait() {
	// There is no graceful shutdown for stdio server, just run until EOF. Server shutdown is
	// achieved by closing the pipe(s).
	d.srv.Run()
}

func createDaemon(in io.Reader, out io.Writer) (*daemon, error) {
	// Get API key
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("DEEPSEEK_API_KEY environment variable is not set")
	}

	// Get prompts directory
	promptsDir := os.Getenv("MONKE_PROMPTS_DIR")
	pl := prompts.NewLoader(promptsDir)
	if promptsDir != "" {
		log.Info().Str("prompts.dir", promptsDir).Msg("Using custom prompts directory")
	} else {
		log.Info().Msg("Using embedded prompts only")
	}

	// Workspace sandbox: use the CWD at startup as the workspace root (MVP decision)
	ws, err := workspace.NewFromCWD()
	if err != nil {
		return nil, fmt.Errorf("failed to initialize workspace: %w", err)
	}
	log.Info().Str("workspace.root", ws.Root().Abs()).Msg("Workspace initialized")

	// Create expensive dependencies once.
	modelClient, err := modelclient.NewDeepSeekClient(&config.ProviderConfig{
		APIKey: apiKey,
		Model:  "deepseek-chat",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create model client: %w", err)
	}

	toolRegistry, err := tools.NewDefaultRegistry(ws)
	if err != nil {
		return nil, fmt.Errorf("failed to create tool registry: %w", err)
	}

	// Create the agent factory closure.
	agentFactory := func() (*agent.Agent, error) {
		agentCfg := &agent.Config{
			MaxRounds: 0, // 0 = unlimited
			Timeout:   3 * time.Minute,
		}
		store := chat.NewInMemoryStore()
		return agent.NewAgent(modelClient, toolRegistry, pl, store, agentCfg)
	}

	// Create the session factory.
	factory, err := appserver.NewFactory(agentFactory)
	if err != nil {
		return nil, fmt.Errorf("failed to create session factory: %w", err)
	}
	log.Info().Msg("Session factory created successfully")

	store := serveradapter.NewStore(factory)
	srv := server.NewServer(in, out, store)
	log.Info().Msg("Stdio server created, ready to accept connections")

	d := &daemon{
		ws:            ws,
		promptsLoader: pl,
		store:         store,
		srv:           srv,
	}
	return d, nil
}

func runDaemon(parent context.Context) error {
	d, err := createDaemon(os.Stdin, os.Stdout)
	if err != nil {
		return err
	}

	if err := d.Run(); err != nil {
		return err
	}

	return nil
}
