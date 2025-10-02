package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/console"
	"github.com/midsbie/monke/internal/errant"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/sigmon"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/ioline"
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
	agent        *agent.Agent
	promptLoader *prompts.Loader
	store        chat.TranscriptStore
	cancel       context.CancelCauseFunc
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

	// TODO: make configurable
	modelName := "deepseek-chat"
	modelClient, err := modelclient.NewDeepSeekClient(&config.ProviderConfig{
		APIKey: apiKey,
		Model:  modelName,
	})
	if err != nil {
		return fmt.Errorf("failed to create model client: %w", err)
	}
	log.Info().Str("model", modelName).Msg("Model client created")

	toolRegistry, err := tools.NewDefaultRegistry(ws)
	if err != nil {
		return fmt.Errorf("failed to create tool registry: %w", err)
	}
	log.Info().Int("tools.count", len(toolRegistry.ToolInfos())).Msg("Tool registry initialized")

	// Create transcript store
	app.store = chat.NewInMemoryStore()
	log.Info().Msg("Transcript store initialized")

	agcfg := &agent.Config{
		MaxRounds: maxAgentRounds,
	}
	if app.agent, err = agent.NewAgent(modelClient, toolRegistry, app.promptLoader, app.store, agcfg); err != nil {
		return fmt.Errorf("failed to create agent: %w", err)
	}
	log.Info().Int("agent.max_rounds", maxAgentRounds).Msg("Agent created")

	fmt.Println("Welcome to Monke - Your Code Agent!")
	fmt.Println("Connected to DeepSeek! Ready to help with your code.")

	fmt.Println("What would you like to do today?")
	fmt.Println("Type /help for available commands or just start asking questions.")
	fmt.Println()

	ctx, cancel := context.WithCancelCause(parent)
	app.cancel = cancel
	defer cancel(nil)

	mon := sigmon.NewSignalMonitor()
	sigEvents := mon.Run(ctx)
	log.Info().Msg("Signal monitor started")

	go func() {
		for e := range sigEvents {
			switch e {
			case sigmon.FirstInterrupt:
				fmt.Println("\n(Hit ^C again to quit)")
				log.Warn().Msg("First interrupt received; waiting for confirmation")
			case sigmon.Terminate:
				log.Warn().Msg("Termination signal received; cancelling context")
				app.cancel(ErrTerminated)
			}
		}
	}()

	ed := ioline.NewEditor(os.Stdin, os.Stdout)
	eofArmed := false

	for {
		mon.Reset()

		var input strings.Builder
		for {
			line, err := ed.ReadLine(ctx, "> ")
			switch {
			case err == context.Canceled || errors.Is(err, ErrTerminated) || errors.Is(err, ErrQuit):
				log.Info().Err(err).Msg("Context cancelled; exiting input loop")
				return err

			case err == io.EOF:
				trimmed := strings.TrimRight(line, "\r\n")

				// Submit if user typed something then hit ^D
				if len(trimmed) > 0 {
					input.WriteString(trimmed)
					log.Debug().Msg("EOF after input; submitting line")
					break
				}

				// Double-tap empty ^D quits
				if !eofArmed {
					eofArmed = true
					fmt.Println("\n(Hit ^D again to quit)")
					log.Warn().Msg("EOF received; armed for quit on next EOF")
					continue
				}

				log.Warn().Msg("Second EOF received; terminating")
				app.cancel(ErrTerminated)
				return context.Cause(ctx)

			case err != nil:
				log.Error().Err(err).Msg("Read error from editor")
				return fmt.Errorf("read error: %w", err)
			}

			line = strings.TrimRight(line, "\r\n")

			// Handle multi-line continuation with trailing backslash
			if strings.HasSuffix(line, "\\") {
				input.WriteString(strings.TrimSuffix(line, "\\"))
				input.WriteString("\n")
				fmt.Print("... ")
				log.Debug().Msg("Continuing multi-line input")
				continue
			}

			input.WriteString(line)
			break
		}

		select {
		case <-ctx.Done():
			log.Info().Err(errant.Cause(ctx)).Msg("Context done while waiting after input; exiting")
			return errant.Cause(ctx)

		default:
			eofArmed = false

			userInput := strings.TrimSpace(input.String())
			if userInput == "" {
				log.Debug().Msg("Empty input; prompting again")
				continue
			}

			if err := app.handleInput(ctx, userInput); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				log.Error().Err(err).Msg("Error handling input")
			}
			if err := ctx.Err(); err != nil {
				log.Info().Err(context.Cause(ctx)).Msg("Exiting after context error post input handling")
				return context.Cause(ctx)
			}
		}
	}
}

func (app *App) Authorize(ctx context.Context, tool tools.ToolProvider, preview string) (agent.AuthorizationResult, error) {
	name := tool.HumanName()

	if tool.IsInternal() || tool.IsSafe() {
		log.Info().Str("tool.name", name).Msg("Internal tool call authorized")
		return agent.AuthorizationResult{
			Status: agent.ToolAuthInternalApproved,
			Reason: "internal tool",
		}, nil
	} else if tool.IsSafe() {
		log.Info().Str("tool.name", name).Msg("Tool call authorized")
		return agent.AuthorizationResult{
			Status: agent.ToolAuthApproved,
			Reason: "safe tool",
		}, nil
	}

	// Ask for explicit authorization before allowing tool execution to proceed
	fmt.Printf("\nTool requested: %s\n%s\n", name, preview)
	log.Info().Str("tool.name", name).Msg("Tool requested; awaiting user authorization")
	log.Debug().Str("tool.preview", preview).Msg("Tool preview")

	approved, err := console.PromptYesNo(
		os.Stdin, os.Stdout,
		fmt.Sprintf("Allow tool '%s' to run? [y/N]: ", name))
	if err != nil {
		fmt.Printf("[Tool denied due to input error: %s]\n%s\n", name, err.Error())
		return agent.AuthorizationResult{
			Status: agent.ToolAuthDeniedPrepError,
			Reason: "input error",
			Err:    err,
		}, nil
	}

	if approved {
		fmt.Printf("[Tool authorized: %s]\n", name)
		log.Info().Str("tool.name", name).Msg("Tool authorized by user")
		return agent.AuthorizationResult{Status: agent.ToolAuthApproved}, nil
	}

	fmt.Println("[Tool denied by user]")
	log.Info().Str("tool.name", name).Msg("Tool denied by user")
	return agent.AuthorizationResult{Status: agent.ToolAuthDeniedByUser}, nil
}

func (app *App) handleInput(ctx context.Context, input string) error {
	if strings.HasPrefix(input, "/") {
		log.Info().Str("command", input).Msg("Handling command input")
		return app.handleCommand(input)
	}

	log.Info().Msg("Starting agent stream with user input")

	stream, err := app.agent.StreamWithToolExecution(ctx, input, app)
	if err != nil {
		log.Error().Err(err).Msg("Failed to start agent stream")
		return fmt.Errorf("agent error: %w", err)
	}

	// Conditionally cancel only on error or ctx cancellation.
	defer func() {
		stream.Cancel()
		_, _ = stream.Wait()
		log.Debug().Msg("Stream cancelled and waited")
	}()

eventLoop:
	for {
		select {
		case <-ctx.Done():
			return errant.Cause(ctx)

		case ev, ok := <-stream.C:
			if !ok {
				log.Info().Msg("Agent stream closed")
				break eventLoop
			}

			switch e := ev.(type) {
			case agent.AssistantMessageEvent:
				log.Info().Int("tokens.input", e.Usage.Input).
					Int("tokens.output", e.Usage.Output).
					Int("tokens.cached", e.Usage.Cached).
					Msg("Assistant message received")

				if e.Message != nil {
					fmt.Println(modelclient.TextFromMessage(e.Message))
				}

			case agent.ToolCallStartEvent:
				nm := e.Tool.HumanName()
				if e.Preview != "" {
					fmt.Printf("• %s: %s\n", nm, e.Preview)
				} else {
					fmt.Printf("• %s\n", nm)
				}

				log.Debug().Str("tool", nm).Msg("Tool call started")

			case agent.ToolResultEvent:
				nm := e.Tool.HumanName()
				log.Info().Str("tool", nm).Msg("Tool execution finished")

				if e.Summary == "" {
					fmt.Printf("  [Tool ended: %s]\n", nm)
					break
				}

				metricsStr := ""
				if len(e.Metrics) > 0 {
					for k, v := range e.Metrics {
						if metricsStr != "" {
							metricsStr += ", "
						}
						metricsStr += fmt.Sprintf("%d %s", v, k)
					}

					metricsStr = "(" + metricsStr + ")"
				}

				durationMs := e.Duration.Milliseconds()
				fmt.Printf("  %s %s [%dms]\n", e.Summary, metricsStr, durationMs)

			case agent.UsageUpdateEvent:
				fmt.Printf("\n[Usage: in=%d (cached=%d), out=%d]\n",
					e.Usage.Input, e.Usage.Cached, e.Usage.Output)
				log.Debug().Int("tokens.input", e.Usage.Input).
					Int("tokens.cached", e.Usage.Cached).
					Int("tokens.output", e.Usage.Output).
					Msg("Usage update")

			case agent.TerminatedEvent:
				if e.Status == agent.StatusToolExecutionExceeded {
					fmt.Println("\n[Agent stopped: max tool rounds exceeded]")
				}
				log.Info().Int("round", e.Round).Str("status", e.Status.String()).Msg("Agent terminated")

			case agent.ErrorEvent:
				log.Error().Err(e.Err).Msg("Stream error")
				return fmt.Errorf("stream error: %w", e.Err)
			}
		}
	}

	return nil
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
		if err := app.agent.ClearTranscript(); err != nil {
			fmt.Printf("Error clearing transcript: %v\n", err)
			log.Error().Err(err).Msg("Failed to clear transcript")
			return err
		}
		fmt.Println("Context cleared.")
		log.Info().Msg("Conversation context cleared")
		return nil
	case "/quit", "/q", "/exit":
		log.Info().Msg("Quit requested by user")
		app.cancel(ErrQuit)
		return nil
	case "/history":
		log.Info().Int("messages", len(app.store.Messages())).Msg("Showing history")
		app.showHistory()
		return nil
	case "/stats":
		log.Info().Msg("Showing stats")
		app.showStats()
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

	fmt.Printf("Unknown command: %s\nType /help for available commands.\n", cmd)
	log.Warn().Str("command", cmd).Msg("Unknown command")
	return nil
}

func (app *App) showHelp() {
	fmt.Println("Available commands:")
	fmt.Println("  /help           - Show this help message")
	fmt.Println("  /clear          - Clear current context (aliases: /new, /reset)")
	fmt.Println("  /quit           - Exit the application (aliases: /q, /exit)")
	fmt.Println("  /history        - Show conversation history")
	fmt.Println("  /stats          - Show token usage statistics")
	fmt.Println("  /prompts        - List all available prompts")
	fmt.Println("  /prompts reload - Reload prompts from files")
	fmt.Println()
	fmt.Println("Multi-line input: End lines with \\ to continue on next line")
	fmt.Println("Regular input: Just type your questions or requests")
}

func (app *App) showHistory() {
	m := app.store.Messages()
	if len(m) == 0 {
		fmt.Println("No conversation history yet.")
		return
	}

	fmt.Println("Conversation History:")
	fmt.Println(strings.Repeat("-", 50))

	for i, msg := range m {
		prefix := (func() string {
			switch msg.Data.Role {
			case schema.User:
				return "< "
			case schema.Assistant:
				return "> "
			case schema.Tool:
				return "! "
			default:
				return "? "
			}
		})()

		fmt.Printf("%d. %s: %s\n", i+1, prefix, msg.Text())
		if msg.Meta.Usage != nil && (msg.Meta.Usage.Input > 0 || msg.Meta.Usage.Output > 0) {
			fmt.Printf("   Tokens: in=%d (cached=%d), out=%d\n", msg.Meta.Usage.Input,
				msg.Meta.Usage.Cached, msg.Meta.Usage.Output)
		}
		fmt.Println()
	}
}

func (app *App) showStats() {
	m := app.store.Messages()
	if len(m) == 0 {
		fmt.Println("No statistics yet.")
		return
	}

	userMessages := 0
	assistantMessages := 0
	toolsInvoked := 0

	for _, msg := range m {
		switch msg.Data.Role {
		case schema.User:
			userMessages++

		case schema.Assistant:
			assistantMessages++

		case schema.Tool:
			toolsInvoked++
		}
	}

	usage := app.store.TotalUsage()
	fmt.Printf("Usage Statistics:\n")
	fmt.Printf("  Messages: %d total (%d user, %d assistant, %d tools)\n",
		len(m), userMessages, assistantMessages, toolsInvoked)
	fmt.Printf("  Tokens: %d in, %d out, %d total (%d cached)\n",
		usage.Input, usage.Output, usage.Input+usage.Output, usage.Cached)
}

func (app *App) listPrompts() {
	prompts, err := app.promptLoader.List()
	if err != nil {
		fmt.Printf("Error listing prompts: %v\n", err)
		log.Error().Err(err).Msg("Failed to list prompts")
		return
	}

	if len(prompts) == 0 {
		fmt.Println("No prompts available.")
		log.Info().Msg("No prompts available to list")
		return
	}

	fmt.Println("Available prompts:")
	fmt.Println(strings.Repeat("-", 50))

	for _, prompt := range prompts {
		source := "embedded"
		if !prompt.IsEmbedded {
			source = "custom"
		}

		fmt.Printf("  %s (%s)", prompt.Name, source)
		if prompt.Description != "" {
			fmt.Printf(" - %s", prompt.Description)
		}
		fmt.Println()
	}

	fmt.Println()
	if promptsDir := os.Getenv("MONKE_PROMPTS_DIR"); promptsDir != "" {
		fmt.Printf("Custom prompts directory: %s\n", promptsDir)
	} else {
		fmt.Println("Set MONKE_PROMPTS_DIR to use custom prompts.")
	}
}

func (app *App) reloadPrompts() {
	app.promptLoader.Reload()
	fmt.Println("Prompts reloaded from files.")
	log.Info().Msg("Prompts reloaded from files")
}
