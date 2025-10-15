package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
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
	"github.com/midsbie/monke/pkg/concurrency"
	"github.com/midsbie/monke/pkg/transcript"
	"github.com/midsbie/monke/pkg/transcript/projector"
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

type embeddedSession struct {
	d         *daemon
	c         *client
	closeOnce sync.Once

	clientIn  *io.PipeReader
	clientOut *io.PipeWriter
}

func (es *embeddedSession) Close() {
	es.closeOnce.Do(func() {
		_ = es.clientOut.Close()
		_ = es.clientIn.Close()

		_ = es.c.sess.Close()
		_ = es.c.conn.Close()

		if !concurrency.RunDeadline(time.Second, func() { es.d.Wait() }) {
			log.Warn().Msg("Daemon did not exit in time")
		}
	})
}

type App struct {
	cancel context.CancelCauseFunc
}

func (app *App) runTUI(parent context.Context) error {
	ctx, cancel := context.WithCancelCause(parent)
	app.cancel = cancel
	defer cancel(nil)

	es, err := app.startEmbeddedSession(ctx)
	if err != nil {
		return err
	}
	defer es.Close()

	ui, store, err := app.initUI(ctx)
	if err != nil {
		return err
	}

	deps := commands.Deps{
		Prompts: es.d.promptsLoader,
		Store:   store,
		OnQuit:  func() { app.cancel(ErrQuit); ui.Close() },
	}
	router := commands.NewRouter(deps)

	go app.forwardEvents(ctx, ui, store, es.c)
	go app.processIntents(ctx, ui, router, store, es.c)
	app.initSeedEvents(store)

	if err := ui.Run(ctx); err != nil {
		return err
	}

	return context.Cause(ctx)
}

func (*App) startEmbeddedSession(parent context.Context) (*embeddedSession, error) {
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()

	cleanup := func() {
		_ = clientIn.Close()
		_ = clientOut.Close()
	}

	d, err := createDaemon(serverIn, serverOut)
	if err != nil {
		cleanup()
		return nil, err
	}

	// d.Run must exit on io.EOF / io.ErrClosedPipe from serverIn/serverOut.
	// Close order: clientOut then clientIn.
	go d.Run()

	c, err := createClient(parent, clientOut, clientIn, d.ws)
	if err != nil {
		cleanup()
		return nil, err
	}

	log.Info().Str("session.id", c.sess.ID()).Str("cwd", d.ws.Root().Abs()).Msg("Client session started")
	es := &embeddedSession{
		d:         d,
		c:         c,
		clientIn:  clientIn,
		clientOut: clientOut,
	}
	return es, nil
}

func (app *App) initUI(parent context.Context) (*tui.AppUI, *transcript.MemStore, error) {
	store := transcript.NewMemStore()
	projr := projector.NewSimple()

	ch, err := store.Subscribe(parent)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to start projector: %w", err)
	}

	go func() {
		logger := log.With().Str("component", "App.initUI.projector").Logger()
		logger.Info().Msg("Starting")
		defer logger.Info().Msg("Exiting")

		for change := range ch {
			evs := store.ReadRange(change.From, change.To)
			projr.Apply(evs)
		}
	}()

	store.Append(transcript.System{
		At: time.Now(),
		Text: `Monke interactive session started

Type /help for a list of commands or just start asking questions.
`})

	// Build TUI facade with read model
	ui, err := tui.New(projr.ReadModel())
	if err != nil {
		return nil, nil, fmt.Errorf("failed to initialize TUI: %w", err)
	}
	return ui, store, nil
}

func (app *App) forwardEvents(ctx context.Context, ui *tui.AppUI, store transcript.Store, c *client) {
	logger := log.With().Str("component", "App.forwardEvents").Logger()
	logger.Info().Msg("Starting")
	defer logger.Info().Msg("Exiting")

	adapter := adapters.NewTUIAdapter(store, ui.Events())

	for {
		select {
		case <-ctx.Done():
			return

		case ev, ok := <-c.sess.Bus().C():
			if !ok {
				return
			}

			// Special case for handling authorization requests
			if authEv, ok := ev.(events.ToolAuthRequestEvent); ok {
				ui.Events().ToolAuthRequest(authEv.Name, authEv.Preview, func(allow bool) {
					if ctx.Err() == nil {
						c.sess.Auth().Respond(authEv.CallID, allow)
					}
				})
				continue
			}

			adapter.Forward(ev)
		}
	}
}

func (app *App) processIntents(ctx context.Context, ui *tui.AppUI, router *commands.Router, store *transcript.MemStore, c *client) {
	logger := log.With().Str("component", "App.processIntents").Logger()
	logger.Info().Msg("Starting")
	defer logger.Info().Msg("Exiting")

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

				pctx, pcancel := context.WithCancel(ctx)
				defer pcancel()
				sr, err := c.sess.Prompt(pctx, it.Text)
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
		_ = conn.Close()
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	c := &client{
		conn: conn,
		sess: sess,
	}
	return c, nil
}
