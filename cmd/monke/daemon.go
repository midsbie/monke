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
	var mc modelclient.ModelClient
	if pc, ok := conf.ResolveModel(options.modelName); !ok {
		return nil, fmt.Errorf("unable to resolve a model")
	} else {
		var err error
		mc, err = modelclient.NewClientFromConfig(ctx, pc)
		if err != nil {
			return nil, fmt.Errorf("failed to create model client: %w", err)
		}

		slog.Info("Model client initialized from config", "model.name", func() string {
			if options.modelName != "" {
				return options.modelName
			}
			return conf.Defaults.Model
		}(), "provider", string(pc.Provider), "model", pc.Model)
	}

	toolRegistry, err := tools.NewDefaultRegistry(ws)
	if err != nil {
		return nil, fmt.Errorf("failed to create tool registry: %w", err)
	}

	agentFactory := func() (*agent.Agent, error) {
		agentCfg := &agent.Config{MaxRounds: 0, Timeout: 3 * time.Minute}
		if conf.Agent.MaxRounds != 0 {
			agentCfg.MaxRounds = conf.Agent.MaxRounds
		}
		if conf.Agent.Timeout != 0 {
			agentCfg.Timeout = conf.Agent.Timeout
		}

		store := chat.NewInMemoryStore()
		return agent.NewAgent(mc, toolRegistry, promptLoader, store, agentCfg)
	}

	factory, err := appserver.NewFactory(agentFactory)
	if err != nil {
		return nil, fmt.Errorf("failed to create session factory: %w", err)
	}

	store := serveradapter.NewStore(factory)
	srv := server.NewServer(in, out, store)
	slog.Info("Stdio server created, ready to accept connections")

	d := &daemon{
		store: store,
		srv:   srv,
	}
	return d, nil
}

func runDaemon(parent context.Context) error {
	d, err := createDaemon(parent, os.Stdin, os.Stdout)
	if err != nil {
		return err
	}

	if err := d.Run(); err != nil {
		return err
	}

	return nil
}
