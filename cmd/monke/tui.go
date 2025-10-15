package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/adapters"
	clientadapter "github.com/midsbie/monke/internal/adapters/acp/client"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/internal/commands"
	"github.com/midsbie/monke/internal/events"
	infrafs "github.com/midsbie/monke/internal/infra/fs"
	"github.com/midsbie/monke/internal/mappings"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/transcript"
	proj "github.com/midsbie/monke/pkg/transcript/projector"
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
	cancel  context.CancelCauseFunc
	adapter *adapters.TUIAdapter
}

func (app *App) runTUI(parent context.Context) error {
	// Create in-process server with bidirectional pipes
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()

	d, err := createDaemon(serverIn, serverOut)
	if err != nil {
		return err
	}

	go func() {
		d.Run()
	}()

	// Create client connection to the in-process server
	c, err := createClient(parent, clientOut, clientIn, d.ws)
	if err != nil {
		return err
	}

	log.Info().Str("session.id", c.sess.ID()).Str("cwd", d.ws.Root().Abs()).Msg("Client session started")

	// Create transcript store and projector
	store := transcript.NewMemStore()
	projr := proj.NewSimple()

	// Start projector subscription to store
	{
		ch, err := store.Subscribe(parent)
		if err != nil {
			return fmt.Errorf("failed to subscribe to store: %w", err)
		}
		go func() {
			for change := range ch {
				evs := store.ReadRange(change.From, change.To)
				projr.Apply(evs)
			}
		}()
	}

	// Seed intro message
	store.Append(transcript.System{
		At: time.Now(),
		Text: `Monke interactive session started

Type /help for a list of commands or just start asking questions.
`})

	// Build TUI facade with read model
	ui, err := tui.New(projr.ReadModel())
	if err != nil {
		return fmt.Errorf("failed to initialize TUI: %w", err)
	}

	// Build command router
	deps := commands.Deps{
		Prompts: d.promptsLoader,
		Store:   store,
		OnQuit:  func() { app.cancel(ErrQuit); ui.Close() },
	}
	router := commands.NewRouter(deps)

	// Build adapter to forward client events from the session bus into the TUI
	app.adapter = adapters.NewTUIAdapter(store, ui.Events())

	ctx, cancel := context.WithCancelCause(parent)
	app.cancel = cancel
	defer func() {
		cancel(nil)
		_ = c.sess.Close()
	}()

	// Wire session event bus to TUI adapter
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-c.sess.Bus().C():
				if !ok {
					return
				}

				// Handle authorization requests specially - show modal instead of transcript
				if authEv, ok := ev.(events.ToolAuthRequestEvent); ok {
					ui.Events().ToolAuthRequest(authEv.Name, authEv.Preview, func(allow bool) {
						c.sess.Auth().Respond(authEv.CallID, allow)
					})
					continue
				}

				// Forward other domain events to the TUI adapter
				app.adapter.Forward(ev)
			}
		}
	}()

	// Start TUI adapter goroutine (for cleanup on context done)
	go app.adapter.Run(ctx)

	// Start TUI intents to router/client adapter goroutine
	go app.processIntents(ctx, ui, router, store, c)

	// Initialize seed events (no-op in release builds)
	app.initSeedEvents()

	if err := ui.Run(ctx); err != nil {
		return err
	}
	return context.Cause(ctx)
}

func (app *App) processIntents(ctx context.Context, ui *tui.AppUI, router *commands.Router, store *transcript.MemStore, c *client) {
	logger := log.With().Str("component", "App.processIntents").Logger()

	for {
		select {
		case <-ctx.Done():
			logger.Info().Msg("Adapter context done")
			return

		case in, ok := <-ui.Intents():
			if !ok {
				logger.Info().Msg("Channel closed")
				return
			}

			switch it := in.(type) {
			case tui.QuitIntent:
				logger.Info().Msg("Quit intent received")
				app.cancel(ErrQuit)
				ui.Close()

			case tui.CommandLineIntent:
				logger.Debug().Str("text", it.Text).Msg("Command line intent received")
				_ = router.Exec(ctx, it.Text)

			case tui.SubmitTextIntent:
				logger.Debug().Str("text", it.Text).Msg("Submit text intent received")
				store.Append(transcript.UserText{At: time.Now(), Text: it.Text})

				sr, err := c.sess.Prompt(ctx, it.Text)
				if err != nil {
					logger.Error().Err(err).Msg("Prompt failed")
					store.Append(transcript.Error{At: time.Now(), Msg: err.Error()})
					sr = types.StopReasonCancelled
				} else {
					logger.Debug().
						Str("stop_reason", string(mappings.StopReasonToACP(sr))).
						Msg("Prompt completed")
				}

				c.sess.Bus().Publish(events.TerminatedEvent{
					At:         time.Now(),
					StopReason: sr,
				})

			default:
				logger.Warn().Interface("intent", in).Msg("Unknown intent type; ignoring")
			}
		}
	}
}

type client struct {
	conn *clientadapter.ClientConnection
	sess appclient.ClientSession
}

func createClient(ctx context.Context, in io.Writer, out io.Reader, ws *workspace.Workspace) (*client, error) {
	fs := infrafs.NewWorkspaceFS(ws)
	store := clientadapter.NewStore(fs)
	conn := clientadapter.NewClientConnection(in, out, store)

	if err := conn.Start(ctx); err != nil {
		return nil, fmt.Errorf("failed to start client connection: %w", err)
	}
	log.Info().Msg("Client connection established")

	sess, err := conn.NewSession(ctx, acp.NewSessionRequest{
		Cwd:        ws.Root().Abs(),
		McpServers: []acp.McpServer{}, // No MCP servers for now
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	c := &client{
		conn: conn,
		sess: sess,
	}
	return c, nil
}
