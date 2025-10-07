package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/midsbie/monke/internal/adapters"
	"github.com/midsbie/monke/internal/client/stdio"
	"github.com/midsbie/monke/internal/commands"
	"github.com/midsbie/monke/internal/core"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/transcript"
	proj "github.com/midsbie/monke/internal/transcript/projector"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/tui"
	"github.com/rs/zerolog/log"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

var ErrQuit = errors.New("quit requested")
var ErrTerminated = errors.New("terminated")

type App struct {
	client       *stdio.Client
	promptLoader *prompts.Loader
	cancel       context.CancelCauseFunc

	// TUI facade and adapter
	ui      *tui.AppUI
	adapter *adapters.TUIAdapter
	store   transcript.Store
	proj    proj.Projector
}

func (app *App) run(parent context.Context) error {
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		log.Error().Msg("DEEPSEEK_API_KEY environment variable is not set")
		return fmt.Errorf("DEEPSEEK_API_KEY environment variable is not set")
	}

	promptsDir := os.Getenv("MONKE_PROMPTS_DIR")
	app.promptLoader = prompts.NewLoader(promptsDir)
	if promptsDir != "" {
		log.Info().Str("prompts.dir", promptsDir).Msg("Using custom prompts directory")
	} else {
		log.Info().Msg("Using embedded prompts only (MONKE_PROMPTS_DIR not set)")
	}

	// Workspace sandbox: use the CWD at startup as the workspace root (MVP decision)
	ws, err := workspace.NewFromCWD()
	if err != nil {
		return fmt.Errorf("failed to initialize workspace: %w", err)
	}
	log.Info().Str("workspace.root", ws.Root().Abs()).Msg("Workspace initialized")

	// Create engine from defaults
	engine, err := core.NewEngineFromDefaults(apiKey, promptsDir, ws)
	if err != nil {
		return fmt.Errorf("failed to create engine: %w", err)
	}
	log.Info().Msg("Engine created")

	// Create in-process server
	client, err := stdio.NewEmbeddedClient(engine)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}
	app.client = client
	log.Info().Msg("Client created")

	// Start client session
	if err := client.Start(agentMaxRounds, time.Duration(agentTimeout)); err != nil {
		return fmt.Errorf("failed to start client session: %w", err)
	}
	log.Info().Msg("Client session started")

	// Create transcript store and projector
	store := transcript.NewMemStore()
	projr := proj.NewSimple()
	app.store = store
	app.proj = projr
	// Start projector subscription to store
	{
		ch, _ := store.Subscribe(parent)
		go func() {
			last := store.Last()
			for change := range ch {
				evs := store.ReadRange(change.From, change.To)
				projr.Apply(evs)
				last = change.To
				_ = last
			}
		}()
	}

	// Seed intro message
	store.Append(transcript.System{At: time.Now(), Text: "Monke interactive session started\n\nType /help for a list of commands or just start asking questions.\n"})

	// Build TUI facade with read model
	u, err := tui.New(projr.ReadModel())
	if err != nil {
		return fmt.Errorf("failed to initialize TUI: %w", err)
	}
	app.ui = u

	// Build command router
	deps := commands.Deps{
		Prompts: app.promptLoader,
		Client:  client,
		Store:   store,
		OnQuit:  func() { app.cancel(ErrQuit); u.Close() },
	}
	router := commands.NewRouter(deps)

	// Build adapter to forward client events into the TUI
	app.adapter = adapters.NewTUIAdapter(store, u.Events(), client)

	ctx, cancel := context.WithCancelCause(parent)
	app.cancel = cancel
	defer func() {
		cancel(nil)
		client.Close()
	}()

	// Start client to TUI adapter goroutine
	go app.adapter.Run(ctx)

	// Start TUI intents to router/client adapter goroutine
	go func() {
		for {
			select {
			case <-ctx.Done():
				log.Info().Msg("TUI intents adapter context done")
				return

			case in, ok := <-u.Intents():
				if !ok {
					log.Info().Msg("TUI intents channel closed")
					return
				}
				switch it := in.(type) {
				case tui.QuitIntent:
					log.Info().Msg("Quit intent received")
					app.cancel(ErrQuit)
					u.Close()

				case tui.CommandLineIntent:
					_ = router.Exec(ctx, it.Text)

				case tui.SubmitTextIntent:
					store.Append(transcript.UserText{At: time.Now(), Text: it.Text})
					if err := client.SendUserMessage(it.Text); err != nil {
						store.Append(transcript.Error{At: time.Now(), Msg: err.Error()})
					}
				default:
					// Unknown intent type; ignore
				}
			}
		}
	}()

	// Initialize seed events (no-op in release builds)
	app.initSeedEvents()

	if err := u.Run(ctx); err != nil {
		return err
	}
	return context.Cause(ctx)
}
