package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	serveradapter "github.com/midsbie/monke/internal/adapters/acp/server"
	"github.com/midsbie/monke/internal/agent"
	appserver "github.com/midsbie/monke/internal/app/agent/server"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/pkg/acp/server"
)

type daemon struct {
	store *serveradapter.Store
	srv   *server.Server
}

func (d *daemon) Run() error {
	slog.Info("Server starting")
	if err := d.srv.Run(); err != nil {
		return fmt.Errorf("server error: %w", err)
	}

	slog.Info("Server stopped")
	return nil
}

func (d *daemon) Wait() {
	// There is no graceful shutdown for stdio server, just run until EOF. Server shutdown is
	// achieved by closing the pipe(s).
	d.srv.Run()
}

func createDaemon(ctx context.Context, in io.Reader, out io.Writer) (*daemon, error) {
	primaryClient, primaryModelConfig, err := resolveModel(ctx, func() string {
		if options.modelName != "" {
			return options.modelName
		}
		return conf.Defaults.Model
	}(), "primary")
	if err != nil {
		return nil, err
	} else if primaryClient == nil || primaryModelConfig == nil {
		return nil, fmt.Errorf("no primary model configured")
	}

	reasoningClient, _, err := resolveModel(ctx, conf.Defaults.ReasoningModel, "reasoning")
	if err != nil {
		return nil, err
	}

	toolRegistry, err := tools.NewDefaultRegistry(ws, reasoningClient)
	if err != nil {
		return nil, fmt.Errorf("failed to create tool registry: %w", err)
	}

	toolsEnabled := !primaryModelConfig.DisableToolCalls
	agentFactory := func() (*agent.Agent, error) {
		agentCfg := &agent.Config{MaxRounds: 0, Timeout: 3 * time.Minute}
		if conf.Agent.MaxRounds != 0 {
			agentCfg.MaxRounds = conf.Agent.MaxRounds
		}
		if conf.Agent.Timeout != 0 {
			agentCfg.Timeout = conf.Agent.Timeout
		}

		store := chat.NewInMemoryStore()
		return agent.NewAgent(primaryClient, toolRegistry, promptLoader, store, agentCfg, toolsEnabled, ws)
	}

	factory, err := appserver.NewFactory(agentFactory)
	if err != nil {
		return nil, fmt.Errorf("failed to create session factory: %w", err)
	}

	store := serveradapter.NewStore(factory, &conf, ws)
	srv := server.NewServer(in, out, store)
	slog.Info("Stdio server created, ready to accept connections")

	d := &daemon{
		store: store,
		srv:   srv,
	}
	return d, nil
}

func runDaemonMode(parent context.Context) error {
	d, err := createDaemon(parent, os.Stdin, os.Stdout)
	if err != nil {
		return err
	}

	if err := d.Run(); err != nil {
		return err
	}

	return nil
}

func resolveModel(ctx context.Context, name string, kind string) (modelclient.ModelClient, *config.ModelEntry, error) {
	if name == "" {
		return nil, nil, nil
	}

	me, err := conf.ResolveModelEntry(name)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to resolve %s model %q: %w", kind, name, err)
	}

	pc := me.ToProviderConfig()
	reasoningClient, err := modelclient.NewClientFromConfig(ctx, pc)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create %s model client: %w", kind, err)
	}

	slog.Info("Initialized model client from config",
		"type", kind, "provider", string(pc.Provider), "model", pc.Model)
	return reasoningClient, me, nil
}
