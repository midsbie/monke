package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/cmd/monke/internal/currentprompt"
	clientadapter "github.com/midsbie/monke/internal/adapters/acp/client"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/internal/commands"
	"github.com/midsbie/monke/internal/events"
	infrafs "github.com/midsbie/monke/internal/infra/fs"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/mappings"
	"github.com/midsbie/monke/internal/transcript/projector"
	"github.com/midsbie/monke/internal/tui"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/concurrency"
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
	cancel        context.CancelCauseFunc
	ui            *tui.AppUI
	currentPrompt currentprompt.CurrentPrompt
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

	ui, projr, err := app.initUI()
	if err != nil {
		return err
	}

	app.ui = ui
	deps := commands.Deps{
		Prompts: es.d.promptsLoader,
		Bus:     es.c.sess.Bus(),
		OnQuit:  app.quit,
	}
	router := commands.NewRouter(deps)

	go app.forwardEvents(ctx, ui, projr, es.c)
	go app.processIntents(ctx, ui, router, es.c)

	projr.Update(func(tx *projector.Txn) {
		tx.AddSystem(`Monke interactive session started

Type /help for a list of commands or just start asking questions.`, time.Now())
	})

	go app.initSeedEvents(projr)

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

func (app *App) initUI() (*tui.AppUI, projector.Projector, error) {
	projr := projector.NewSimple()

	ui, err := tui.New(projr.ReadModel())
	if err != nil {
		return nil, nil, fmt.Errorf("failed to initialize TUI: %w", err)
	}
	return ui, projr, nil
}

func (app *App) forwardEvents(ctx context.Context, ui *tui.AppUI, proj projector.Projector, c *client) {
	logger := logging.Sub("App.forwardEvents")
	logger.Info().Msg("Starting")
	defer logger.Info().Msg("Exiting")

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
				// Also project the event so the UI shows pending tool
			}

			logger.Trace().Str("type", fmt.Sprintf("%T", ev)).Interface("event", ev).
				Msg("Forwarding event to projector")
			proj.Apply([]events.Event{ev})
		}
	}
}

func (app *App) processIntents(ctx context.Context, ui *tui.AppUI, router *commands.Router, c *client) {
	logger := logging.Sub("App.processIntents")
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

			logger.Debug().Interface("intent", in).
				Str("type", fmt.Sprintf("%T", in)).
				Msg("Processing intent")

			switch it := in.(type) {
			case tui.QuitIntent:
				app.quit()

			case tui.CommandLineIntent:
				if err := c.sess.Bus().Publish(events.NewUserText(it.Text)); err != nil {
					logger.Error().Err(err).Msg("Failed to publish user text event")
				} else if err := router.Exec(ctx, it.Text); err != nil {
					logger.Error().Err(err).Str("command", it.Text).Msg("Command execution failed")
				}

			case tui.CancelTurnIntent:
				if err := app.currentPrompt.Cancel(); err != nil {
					logger.Error().Err(err).Msg("Unable to cancel ongoing turn")
				}
				// Always notifying server
				if err := c.sess.Cancel(ctx); err != nil {
					logger.Error().Err(err).Msg("Failed to send cancel notification to server")
				}

			case tui.SubmitTextIntent:
				pctx, pcancel := context.WithCancel(ctx)
				if err := app.currentPrompt.Start(pcancel); err != nil {
					pcancel()
					logger.Error().Err(err).Msg("Unable to start turn")
					break
				}

				go func() {
					defer func() { _ = app.currentPrompt.Cancel() }()

					if err := c.sess.Bus().Publish(events.NewTurnBegin()); err != nil {
						logger.Error().Err(err).Msg("Failed to publish TurnBegin event")
						return
					}

					if err := c.sess.Bus().Publish(events.NewUserText(it.Text)); err != nil {
						logger.Error().Err(err).Msg("Failed to publish user text event")
						return
					}

					sr, err := c.sess.Prompt(pctx, it.Text)
					if err != nil {
						logger.Error().Err(err).Msg("Prompt failed")
						if err2 := c.sess.Bus().Publish(events.NewError(events.ErrorCodeUnknown, err.Error(), nil)); err2 != nil {
							logger.Warn().Err(err2).Msg("Failed to publish Error event")
						}

						sr = types.StopReasonCancelled
					} else {
						logger.Debug().
							Str("stop_reason", string(mappings.StopReasonToACP(sr))).
							Msg("Prompt completed")
					}

					if err := c.sess.Bus().Publish(events.NewTurnEnd(sr)); err != nil {
						logger.Error().Err(err).Msg("Failed to publish TurnEnd event")
					}
				}()

			default:
				logger.Warn().Interface("intent", in).Msg("Unknown intent type; ignoring")
			}
		}
	}
}

func (app *App) quit() {
	app.cancel(ErrQuit)
	app.ui.Close()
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
