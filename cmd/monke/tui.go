package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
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
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/tui"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/concurrency"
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
			slog.Warn("Daemon did not exit in time")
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

	ui, model, err := app.initUI()
	if err != nil {
		return err
	}

	app.ui = ui
	deps := commands.Deps{
		Prompts: promptLoader,
		Bus:     es.c.sess.Bus(),
		OnQuit:  app.quit,
	}
	router := commands.NewRouter(deps)

	go app.forwardEvents(ctx, ui, model, es.c)
	go app.processIntents(ctx, ui, router, es.c)

	// Add initial system message to history
	model.Apply(events.NewSystem(`Monke interactive session started
Type /help for a list of commands or just start asking questions.`))

	go app.initSeedEvents(model)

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

	d, err := createDaemon(parent, serverIn, serverOut)
	if err != nil {
		cleanup()
		return nil, err
	}

	// d.Run must exit on io.EOF / io.ErrClosedPipe from serverIn/serverOut.
	// Close order: clientOut then clientIn.
	go d.Run()

	c, err := createClient(parent, clientOut, clientIn, ws)
	if err != nil {
		cleanup()
		return nil, err
	}

	slog.Info("Client session started", "session.id", c.sess.ID(), "cwd", ws.Root().Abs())
	es := &embeddedSession{
		d:         d,
		c:         c,
		clientIn:  clientIn,
		clientOut: clientOut,
	}
	return es, nil
}

func (app *App) initUI() (*tui.AppUI, *transcript.TranscriptModel, error) {
	model := transcript.NewTranscriptModel()

	ui, err := tui.New(model)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to initialize TUI: %w", err)
	}
	return ui, model, nil
}

func (app *App) forwardEvents(ctx context.Context, ui *tui.AppUI, model *transcript.TranscriptModel, c *client) {
	logger := logging.Sub("App.forwardEvents")
	logger.Info("Starting")
	defer logger.Info("Exiting")

	for {
		select {
		case <-ctx.Done():
			return

		case ev, ok := <-c.sess.Bus().C():
			if !ok {
				return
			}

			switch ev := ev.(type) {
			case events.TurnBeginEvent:
				ui.Events().BeginTurn()

			case events.TurnEndEvent:
				ui.Events().EndTurn()

			// Special case for handling authorization requests
			case events.ToolAuthRequestEvent:
				ui.Events().RequestToolAuth(ev.Name, ev.Preview, func(allow bool) {
					if ctx.Err() == nil {
						c.sess.Auth().Respond(ev.CallID, allow)
					}
				})
			}

			logger.Debug("Forwarding event to transcript model",
				"type", fmt.Sprintf("%T", ev),
				"event", ev)
			model.Apply(ev)
		}
	}
}

func (app *App) processIntents(ctx context.Context, ui *tui.AppUI, router *commands.Router, c *client) {
	logger := logging.Sub("App.processIntents")
	logger.Info("Starting")
	defer logger.Info("Exiting")

	for {
		select {
		case <-ctx.Done():
			logger.Info("Adapter context done")
			return

		case in, ok := <-ui.Intents():
			if !ok {
				logger.Info("Channel closed")
				return
			}

			logger.Debug("Processing intent",
				"intent", in,
				"type", fmt.Sprintf("%T", in))

			switch it := in.(type) {
			case tui.QuitIntent:
				app.quit()

			case tui.CommandLineIntent:
				if err := c.sess.Bus().Publish(events.NewUserText(it.Text)); err != nil {
					logger.Error("Failed to publish user text event", "error", err)
				} else if err := router.Exec(ctx, it.Text); err != nil {
					logger.Error("Command execution failed", "error", err, "command", it.Text)
				}

			case tui.CancelTurnIntent:
				if err := app.currentPrompt.Cancel(); err != nil {
					logger.Error("Unable to cancel ongoing turn", "error", err)
				}
				// Always notifying server
				if err := c.sess.Cancel(ctx); err != nil {
					logger.Error("Failed to send cancel notification to server", "error", err)
				}

			case tui.SubmitTextIntent:
				pctx, pcancel := context.WithCancel(ctx)
				if err := app.currentPrompt.Start(pcancel); err != nil {
					pcancel()
					logger.Error("Unable to start turn", "error", err)
					break
				}

				go func() {
					defer func() { _ = app.currentPrompt.Cancel() }()

					if err := c.sess.Bus().Publish(events.NewTurnBegin()); err != nil {
						logger.Error("Failed to publish TurnBegin event", "error", err)
						return
					}

					if err := c.sess.Bus().Publish(events.NewUserText(it.Text)); err != nil {
						logger.Error("Failed to publish user text event", "error", err)
						return
					}

					sr, err := c.sess.Prompt(pctx, it.Text)

					// Handle errors from return value or stop reason
					if err != nil || sr == types.StopReasonError {
						logger.Error("Prompt failed", "error", err, "stop_reason", sr)

						errMsg := "An error occurred"
						if err != nil {
							errMsg = err.Error()
						}

						if err2 := c.sess.Bus().Publish(events.NewError(events.ErrorCodeUnknown, errMsg, nil)); err2 != nil {
							logger.Warn("Failed to publish Error event", "error", err2)
						}

						sr = types.StopReasonError
					} else {
						logger.Debug("Prompt completed",
							"stop_reason", string(mappings.StopReasonToACP(sr)))
					}

					if err := c.sess.Bus().Publish(events.NewTurnEnd(sr)); err != nil {
						logger.Error("Failed to publish TurnEnd event", "error", err)
					}
				}()

			default:
				logger.Warn("Unknown intent type; ignoring", "intent", in)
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
	slog.Info("Client connection established")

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
