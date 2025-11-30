package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"github.com/midsbie/monke/cmd/monke/internal/currentprompt"
	"github.com/midsbie/monke/cmd/monke/internal/sessionruntime"
	clientadapter "github.com/midsbie/monke/internal/adapters/acp/client"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/internal/commands"
	"github.com/midsbie/monke/internal/events"
	infrafs "github.com/midsbie/monke/internal/infra/fs"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/tui"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

var ErrQuit = errors.New("quit requested")
var ErrTerminated = errors.New("terminated")

// TranscriptModel abstracts the transcript model behavior, independent of the concrete
// implementation.
type TranscriptModel interface {
	// Close finalizes the model and releases resources.
	Close()

	// History returns a read-only view of committed transcript entries.
	History() transcript.HistoryReader

	// Round returns a read-only view of the live, in-progress round.
	Round() transcript.LiveRoundReader

	// TokenUsage returns the current token usage snapshot.
	TokenUsage() types.TokenUsage

	// MessageCounters returns the current message counters.
	MessageCounters() types.MessageCounters

	// Reset clears state and starts a new epoch.
	Reset()

	// Apply feeds an event into the transcript model state machine.
	Apply(ev events.Event)
}

// SessionRuntime abstracts session lifecycle management, independent of the
// concrete Runtime implementation.
type SessionRuntime interface {
	// Close releases all underlying resources.
	Close()

	// CurrentSession returns the active session, if any.
	CurrentSession() appclient.ClientSession

	// NewSession closes any existing session and creates a fresh one.
	NewSession(ctx context.Context) (appclient.ClientSession, error)

	// Workspace returns the workspace associated with the runtime.
	Workspace() *workspace.Workspace
}

// SessionBusReaderWriter abstracts publish/swap operations for a session event bus.
type SessionBusReaderWriter interface {
	Publish(ev events.Event) error
	Swap(bus commands.Publisher)
}

type App struct {
	cancel context.CancelCauseFunc

	transcript    TranscriptModel
	sessionBus    SessionBusReaderWriter
	currentPrompt currentprompt.CurrentPrompt

	mu             sync.RWMutex
	sessionRuntime SessionRuntime
}

func NewApp(rt SessionRuntime, tm TranscriptModel, sb SessionBusReaderWriter) *App {
	return &App{
		sessionRuntime: rt,
		transcript:     tm,
		sessionBus:     sb,
	}
}

func (app *App) Run(parent context.Context) (err error) {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)

	app.cancel = cancel
	defer app.sessionRuntime.Close()

	history := tui.NewMemoryHistory()
	ui, err := tui.New(app.currentWorkspace(), app.transcript, history)
	if err != nil {
		return fmt.Errorf("failed to initialize TUI: %w", err)
	}

	if err = app.newSession(ctx, ui); err != nil {
		return err
	}

	// Load custom commands from workspace
	customCommands, _ := commands.LoadCustomCommands(app.currentWorkspace())

	deps := commands.Deps{
		Prompts:           promptLoader,
		Bus:               app.sessionBus,
		Workspace:         app.currentWorkspace(),
		CustomCommands:    customCommands,
		OnQuit:            app.handleQuit,
		OnClear:           func(ctx context.Context) error { return app.handleClear(ctx, ui) },
		OnWorkspaceChange: func(ctx context.Context, path string) error { return app.handleWorkspaceChange(ctx, ui, path) },
		OnSubmitPrompt:    func(text string) { ui.SubmitPrompt(text) },
	}
	router := commands.NewRouter(deps)
	go app.processIntents(ctx, ui, router)

	app.transcript.Apply(events.NewSystem(`Monke interactive session started
Type /help for a list of commands or just start asking questions.`))

	go app.initSeedEvents(app.transcript)

	if err := ui.Run(ctx); err != nil {
		return err
	}

	return context.Cause(ctx)
}

func (app *App) currentSession() appclient.ClientSession {
	app.mu.RLock()
	defer app.mu.RUnlock()
	if app.sessionRuntime == nil {
		return nil
	}
	return app.sessionRuntime.CurrentSession()
}

func (app *App) currentWorkspace() *workspace.Workspace {
	app.mu.RLock()
	defer app.mu.RUnlock()
	if app.sessionRuntime == nil {
		return nil
	}
	return app.sessionRuntime.Workspace()
}

func (app *App) processIntents(ctx context.Context, ui *tui.AppUI, router *commands.Router) {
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
				if err := app.sessionBus.Publish(events.NewUserText(it.Text)); err != nil {
					logger.Error("Failed to publish user text event", "error", err)
				} else if err := router.Exec(ctx, it.Text); err != nil {
					logger.Error("Command execution failed", "error", err, "command", it.Text)
				}

			case tui.CancelTurnIntent:
				if err := app.currentPrompt.Cancel(); err != nil {
					logger.Error("Unable to cancel ongoing turn", "error", err)
				}
				// Always notifying server
				if sess := app.currentSession(); sess != nil {
					if err := sess.Cancel(ctx); err != nil {
						logger.Error("Failed to send cancel notification to server", "error", err)
					}
				} else {
					logger.Warn("Cancel intent received with no active session")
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

					sess := app.currentSession()
					if sess == nil {
						logger.Warn("Submit intent received with no active session")
						return
					}

					sr, err := sess.Prompt(pctx, it.Text)
					if err != nil || sr == types.StopReasonError {
						logger.Error("Prompt failed", "error", err, "stop_reason", sr)
					}
				}()

			default:
				logger.Warn("Unknown intent type; ignoring", "intent", in)
			}
		}
	}
}

func (app *App) newSession(ctx context.Context, ui *tui.AppUI) error {
	app.mu.RLock()
	rt := app.sessionRuntime
	model := app.transcript
	app.mu.RUnlock()

	if err := app.currentPrompt.Cancel(); err != nil && !errors.Is(err, currentprompt.ErrNoActivePrompt) {
		// Non-fatal: log via stderr logger
		slog.Warn("Failed to cancel active prompt during clear", "error", err)
	}

	sess, err := rt.NewSession(ctx)
	if err != nil {
		return err
	}

	model.Reset()
	app.sessionBus.Swap(sess.Bus())

	go forwardEvents(ctx, ui, model, sess)

	return nil
}

func (app *App) quit() {
	app.cancel(ErrQuit)
}

func (app *App) handleClear(ctx context.Context, ui *tui.AppUI) error {
	return app.newSession(ctx, ui)
}

func (app *App) handleWorkspaceChange(ctx context.Context, ui *tui.AppUI, newPath string) error {
	// Create new workspace
	newWs, err := workspace.New(newPath)
	if err != nil {
		return fmt.Errorf("failed to create workspace: %w", err)
	}

	// Create new sessionruntime with the new workspace
	newRt, err := sessionruntime.NewRuntime(ctx, newWs, newDaemon, newClientConnection)
	if err != nil {
		return fmt.Errorf("failed to create session runtime: %w", err)
	}

	// Close old sessionruntime
	app.mu.Lock()
	oldRt := app.sessionRuntime
	app.sessionRuntime = newRt
	app.mu.Unlock()

	if oldRt != nil {
		oldRt.Close()
	}

	slog.Info("Workspace changed", "workspace.root", newWs.Root().Abs())

	// Start new session
	if err := app.newSession(ctx, ui); err != nil {
		return err
	}

	ui.Events().WorkspaceChanged(newWs)

	return nil
}

func (app *App) handleQuit() {
	app.quit()
}

// Factory methods

func newDaemon(c context.Context, in io.Reader, out io.Writer) (sessionruntime.Daemon, error) {
	return createDaemon(c, in, out)
}

func newClientConnection(ctx context.Context, in io.Writer, out io.Reader, ws *workspace.Workspace) (*clientadapter.ClientConnection, error) {
	fs := infrafs.NewWorkspaceFS(ws)
	store := clientadapter.NewStore(fs)
	conn := clientadapter.NewClientConnection(in, out, store)

	if err := conn.Start(ctx); err != nil {
		return nil, fmt.Errorf("failed to start client connection: %w", err)
	}
	slog.Info("Client connection established")

	return conn, nil
}

func forwardEvents(ctx context.Context, ui *tui.AppUI, model TranscriptModel, sess appclient.ClientSession) {
	logger := logging.Sub("App.forwardEvents")
	logger.Info("Starting")
	defer logger.Info("Exiting")

	for {
		select {
		case <-ctx.Done():
			return

		case ev, ok := <-sess.Bus().C():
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
				ui.Events().RequestToolAuth(ev.Name, ev.PermissionText, func(allow bool, remember bool) {
					if ctx.Err() == nil {
						sess.Auth().Respond(ev.CallID, appclient.AuthorizationDecision{Allow: allow, Remember: remember})
					}
				})

			case events.BarrierEvent:
				// Acknowledge barrier without forwarding to transcript/UI
				if ev.Done != nil {
					close(ev.Done)
				}
				// Skip applying to transcript
				continue
			}

			logger.Debug("Forwarding event to transcript model",
				"type", fmt.Sprintf("%T", ev),
				"event", ev)
			model.Apply(ev)
		}
	}
}
