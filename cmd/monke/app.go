package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/client/stdio"
	"github.com/midsbie/monke/internal/core"
	"github.com/midsbie/monke/internal/prompts"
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
	sigCount     int
	client       *stdio.Client
	promptLoader *prompts.Loader
	cancel       context.CancelCauseFunc

	// TUI integration
	ui         *tea.Program
	authCorrID string // correlation ID for pending auth request
	authCh     chan bool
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
	if err := client.Start(maxAgentRounds, 180000); err != nil {
		return fmt.Errorf("failed to start client session: %w", err)
	}
	log.Info().Msg("Client session started")

	// Build TUI model and program
	m := tui.NewModel(
		tui.WithHeader("[m:0][a:0][t:0]  [i:0][o:0][c:0]"),
		tui.WithSubmit(func(s string) tea.Cmd { return app.handleSubmitCmd(parent, s) }),
		tui.WithAuth(func(allow bool) tea.Cmd { return app.handleAuthDecision(allow) }),
		tui.WithQuit(func() tea.Cmd { app.cancel(ErrQuit); return tea.Quit }),
	)
	p := tea.NewProgram(m, tea.WithAltScreen())
	app.ui = p

	ctx, cancel := context.WithCancelCause(parent)
	app.cancel = cancel
	defer func() {
		cancel(nil)
		client.Close()
	}()

	// Start event bridge goroutine
	go app.bridgeClientEvents()

	// Initialize seed events (no-op in release builds)
	app.initSeedEvents()

	if _, err := p.Run(); err != nil {
		return err
	}
	return context.Cause(ctx)
}

// bridgeClientEvents forwards events from client to TUI
func (app *App) bridgeClientEvents() {
	for ev := range app.client.Events() {
		app.forwardClientEvent(ev)
	}
}

// forwardClientEvent forwards a single client event to TUI
func (app *App) forwardClientEvent(ev stdio.ClientEvent) {
	switch e := ev.(type) {
	case stdio.AssistantChunkEvent:
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: e.Text})
			app.ui.Send(tui.AgentTextDoneMsg{})
		}

	case stdio.AssistantDoneEvent:
		// Already sent with chunk

	case stdio.ToolStartEvent:
		if app.ui != nil {
			app.ui.Send(tui.ToolStartMsg{Name: e.Name, Preview: e.Preview})
		}

	case stdio.ToolEndEvent:
		if app.ui != nil {
			app.ui.Send(tui.ToolEndMsg{Name: e.Name, Summary: e.Summary, Ms: e.Ms, Metrics: e.Metrics})
		}

	case stdio.UsageEvent:
		if app.ui != nil {
			app.ui.Send(tui.UsageMsg{In: e.In, Out: e.Out, Cached: e.Cached})
		}

	case stdio.TerminatedEvent:
		var msg string
		if e.Status == "tool_execution_exceeded" {
			msg = "\n[Agent stopped: max tool rounds exceeded]\n"
		} else {
			msg = "\n[Done]\n"
		}
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: msg})
			app.ui.Send(tui.SpinnerStopMsg{})
		}

	case stdio.ErrorEvent:
		if app.ui != nil {
			app.ui.Send(tui.ErrorMsg{Err: e.Err})
			app.ui.Send(tui.SpinnerStopMsg{})
		}

	case stdio.AuthRequestEvent:
		// Store correlation ID and show modal
		app.authCorrID = e.CorrID
		if app.ui != nil {
			app.ui.Send(tui.ToolAuthRequestMsg{Name: e.Name, Preview: e.Preview})
		}
	}
}

func (app *App) handleCommand(command string) error {
	parts := strings.Fields(command)
	if len(parts) == 0 {
		return nil
	}

	cmd := strings.ToLower(parts[0])

	switch cmd {
	case "/help":
		log.Info().Msg("Showing help")
		app.showHelp()
		return nil
	case "/clear", "/new", "/reset":
		// TODO: implement clear via protocol
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: "Clear not yet implemented in client mode.\n"})
		}
		log.Warn().Msg("Clear command not yet implemented in client mode")
		return nil
	case "/quit", "/q", "/exit":
		log.Info().Msg("Quit requested by user")
		app.cancel(ErrQuit)
		return nil
	case "/history":
		// TODO: implement history via protocol
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: "History not yet implemented in client mode.\n"})
		}
		log.Warn().Msg("History command not yet implemented in client mode")
		return nil
	case "/stats":
		// TODO: implement stats via protocol
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: "Stats not yet implemented in client mode.\n"})
		}
		log.Warn().Msg("Stats command not yet implemented in client mode")
		return nil
	case "/prompts":
		if len(parts) == 1 {
			log.Info().Msg("Listing prompts")
			app.listPrompts()
			return nil
		}

		switch parts[1] {
		case "reload":
			log.Info().Msg("Reloading prompts")
			app.reloadPrompts()
			return nil
		}
	}

	if app.ui != nil {
		app.ui.Send(tui.AgentTextChunkMsg{Text: fmt.Sprintf("Unknown command: %s\nType /help for available commands.\n", cmd)})
	}
	log.Warn().Str("command", cmd).Msg("Unknown command")
	return nil
}

func (app *App) showHelp() {
	if app.ui != nil {
		app.ui.Send(tui.AgentTextChunkMsg{Text: "Available commands:\n" +
			"  /help           - Show this help message\n" +
			"  /clear          - Clear current context (aliases: /new, /reset)\n" +
			"  /quit           - Exit the application (aliases: /q, /exit)\n" +
			"  /history        - Show conversation history\n" +
			"  /stats          - Show token usage statistics\n" +
			"  /prompts        - List all available prompts\n" +
			"  /prompts reload - Reload prompts from files\n\n" +
			"Multi-line input: Ctrl+J for newline\n"})
		return
	}
}

func (app *App) listPrompts() {
	prompts, err := app.promptLoader.List()
	if err != nil {
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: fmt.Sprintf("Error listing prompts: %v\n", err)})
		}
		log.Error().Err(err).Msg("Failed to list prompts")
		return
	}

	if len(prompts) == 0 {
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: "No prompts available.\n"})
		}
		log.Info().Msg("No prompts available to list")
		return
	}

	if app.ui != nil {
		app.ui.Send(tui.AgentTextChunkMsg{Text: "Available prompts:\n"})
		app.ui.Send(tui.AgentTextChunkMsg{Text: strings.Repeat("-", 50) + "\n"})
	}

	for _, prompt := range prompts {
		source := "embedded"
		if !prompt.IsEmbedded {
			source = "custom"
		}

		if app.ui != nil {
			line := fmt.Sprintf("  %s (%s)", prompt.Name, source)
			if prompt.Description != "" {
				line += fmt.Sprintf(" - %s", prompt.Description)
			}
			app.ui.Send(tui.AgentTextChunkMsg{Text: line + "\n"})
		}
	}

	if promptsDir := os.Getenv("MONKE_PROMPTS_DIR"); promptsDir != "" {
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: fmt.Sprintf("\nCustom prompts directory: %s\n", promptsDir)})
		}
	} else {
		if app.ui != nil {
			app.ui.Send(tui.AgentTextChunkMsg{Text: "\nSet MONKE_PROMPTS_DIR to use custom prompts.\n"})
		}
	}
}

func (app *App) reloadPrompts() {
	app.promptLoader.Reload()
	if app.ui != nil {
		app.ui.Send(tui.AgentTextChunkMsg{Text: "Prompts reloaded from files.\n"})
	}
	log.Info().Msg("Prompts reloaded from files")
}

// handleSubmitCmd processes a user submission from the TUI.
func (app *App) handleSubmitCmd(ctx context.Context, s string) tea.Cmd {
	// Slash commands are handled synchronously and output to transcript
	if strings.HasPrefix(s, "/") {
		return func() tea.Msg {
			if err := app.handleCommand(s); err != nil {
				if app.ui != nil {
					app.ui.Send(tui.ErrorMsg{Err: err})
				}
			}
			return nil
		}
	}

	// Send user message via client
	return func() tea.Msg {
		if app.ui != nil {
			app.ui.Send(tui.SpinnerStartMsg{})
		}

		if err := app.client.SendUserMessage(s); err != nil {
			if app.ui != nil {
				app.ui.Send(tui.ErrorMsg{Err: err})
				app.ui.Send(tui.SpinnerStopMsg{})
			}
		}

		return nil
	}
}

func (app *App) handleAuthDecision(allow bool) tea.Cmd {
	return func() tea.Msg {
		if app.authCorrID != "" {
			if err := app.client.AuthorizeTool(app.authCorrID, allow); err != nil {
				log.Error().Err(err).Msg("Failed to send authorization decision")
				if app.ui != nil {
					app.ui.Send(tui.ErrorMsg{Err: err})
				}
			}
			app.authCorrID = ""
		}
		return nil
	}
}
