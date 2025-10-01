package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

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
	transcript   chat.Transcript
	sigCount     int
	agent        *agent.Agent
	promptLoader *prompts.Loader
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

	agcfg := &agent.Config{
		MaxRounds: maxAgentRounds,
	}
	if app.agent, err = agent.NewAgent(modelClient, toolRegistry, app.promptLoader, agcfg); err != nil {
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

func (app *App) handleInput(ctx context.Context, input string) error {
	if strings.HasPrefix(input, "/") {
		log.Info().Str("command", input).Msg("Handling command input")
		return app.handleCommand(input)
	}

	user := chat.NewUserMessage(chat.GenerateTurnID(), input, time.Now())
	app.transcript.Append(user)
	log.Info().Msg("User message appended; starting agent stream")

	msgs := app.transcript.Context()
	stream, err := app.agent.StreamWithToolExecution(ctx, msgs)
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

			switch ev.Kind {
			case agent.EventAssistantMessage:
				m := &chat.Message{
					ID:   chat.GenerateTurnID(),
					Data: ev.Message,
					Meta: chat.Meta{
						CreatedAt: ev.At,
						Usage:     &ev.Usage,
					},
				}
				app.transcript.Append(m)
				log.Info().Int("tokens.input", ev.Usage.Input).
					Int("tokens.output", ev.Usage.Output).
					Int("tokens.cached", ev.Usage.Cached).
					Msg("Assistant message received")
				fmt.Println(m.Text())

			case agent.EventToolCallStart:
				authResult := app.authorizeToolCall(ctx, ev)
				select {
				case ev.AuthorizeCh <- authResult:
					log.Debug().
						Str("tool.name", ev.ToolName).
						Msg("Authorization result sent")
				case <-ctx.Done():
					log.Info().Err(errant.Cause(ctx)).
						Msg("Context done before authorization could be sent")
					return errant.Cause(ctx)
				}

			case agent.EventToolResult:
				tool := &chat.Message{
					ID:   chat.GenerateTurnID(),
					Data: ev.Message,
					Meta: chat.Meta{
						CreatedAt: ev.At,
						Tool: &chat.ToolMeta{
							ToolCallID:  ev.Message.ToolCallID,
							Terminating: false, // termination will be signaled by EventTerminated
						},
					},
				}
				app.transcript.Append(tool)
				fmt.Println(ev.ToolOutput)
				fmt.Printf("\n[Tool ended: %s]\n", ev.ToolName)
				log.Info().Str("tool", ev.ToolName).Msg("Tool execution finished")

			case agent.EventUsageUpdate:
				fmt.Printf("\n[Usage: in=%d (cached=%d), out=%d]\n",
					ev.Usage.Input, ev.Usage.Cached, ev.Usage.Output)
				log.Debug().Int("tokens.input", ev.Usage.Input).
					Int("tokens.cached", ev.Usage.Cached).
					Int("tokens.output", ev.Usage.Output).
					Msg("Usage update")

			case agent.EventTerminated:
				status := "unknown"
				switch ev.Status {
				case agent.StatusOK:
					status = "ok"
				case agent.StatusToolExecutionExceeded:
					status = "max_rounds_exceeded"
					fmt.Println("\n[Agent stopped: max tool rounds exceeded]")
				}
				log.Info().Int("round", ev.Round).Str("status", status).Msg("Agent terminated")

			case agent.EventError:
				log.Error().Err(ev.Err).Msg("Stream error")
				return fmt.Errorf("stream error: %w", ev.Err)
			}
		}
	}

	return nil
}

func (app *App) authorizeToolCall(ctx context.Context, ev agent.Event) agent.AuthorizationResult {
	preview, err := ev.ToolProvider.Preview(ctx, ev.ToolArgs)
	if err != nil {
		fmt.Printf("[Tool denied due to preparation error: %s]\n%s\n", ev.ToolProvider.HumanName(), err.Error())
		log.Warn().
			Str("tool.name", ev.ToolName).
			Err(err).
			Msg("Tool denied due to preparation error")

		return agent.AuthorizationResult{
			Status: agent.ToolAuthDeniedPrepError,
			Reason: "tool validation error",
			Err:    err,
		}
	}

	if ev.ToolProvider.IsInternal() {
		fmt.Printf("[Tool authorized: %s]\n", ev.ToolProvider.HumanName())
		log.Info().Str("tool.name", ev.ToolName).Msg("Internal tool call authorized")

		return agent.AuthorizationResult{
			Status: agent.ToolAuthInternalApproved,
			Reason: "internal tool",
		}
	}

	// Ask for explicit authorization before allowing tool execution to proceed.
	fmt.Printf("\nTool requested: %s\n%s\n", ev.ToolProvider.HumanName(), preview)
	log.Info().Str("tool.name", ev.ToolName).
		Msg("Tool requested; awaiting user authorization")
	log.Debug().Str("tool.preview", preview).Msg("Tool preview")

	approved, err := console.PromptYesNo(
		os.Stdin, os.Stdout,
		fmt.Sprintf("Allow tool '%s' to run? [y/N]: ", ev.ToolProvider.HumanName()))
	if err != nil {
		fmt.Printf("[Tool denied due to input error: %s]\n%s\n", ev.ToolProvider.HumanName(), err.Error())
		return agent.AuthorizationResult{
			Status: agent.ToolAuthDeniedPrepError,
			Reason: "input error",
			Err:    err,
		}
	}

	if approved {
		fmt.Printf("[Tool authorized: %s]\n", ev.ToolProvider.HumanName())
		log.Info().Str("tool.name", ev.ToolName).Msg("Tool authorized by user")
		return agent.AuthorizationResult{Status: agent.ToolAuthApproved}
	}

	fmt.Println("[Tool denied by user]")
	log.Info().Str("tool.name", ev.ToolName).Msg("Tool denied by user")
	return agent.AuthorizationResult{Status: agent.ToolAuthDeniedByUser}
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
		app.clearHistory()
		fmt.Println("Context cleared.")
		log.Info().Msg("Conversation context cleared")
		return nil
	case "/quit", "/q", "/exit":
		log.Info().Msg("Quit requested by user")
		app.cancel(ErrQuit)
		return nil
	case "/history":
		log.Info().Int("messages", len(app.transcript.Messages)).Msg("Showing history")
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

func (app *App) clearHistory() {
	app.transcript = chat.Transcript{}
}

func (app *App) showHistory() {
	if app.transcript.Empty() {
		fmt.Println("No conversation history yet.")
		return
	}

	fmt.Println("Conversation History:")
	fmt.Println(strings.Repeat("-", 50))

	for i, msg := range app.transcript.Messages {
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
	if app.transcript.Empty() {
		fmt.Println("No statistics yet.")
		return
	}

	userMessages := 0
	assistantMessages := 0
	toolsInvoked := 0

	for _, msg := range app.transcript.Messages {
		switch msg.Data.Role {
		case schema.User:
			userMessages++

		case schema.Assistant:
			assistantMessages++

		case schema.Tool:
			toolsInvoked++
		}
	}

	fmt.Printf("Usage Statistics:\n")
	fmt.Printf("  Messages: %d total (%d user, %d assistant, %d tools)\n",
		len(app.transcript.Messages), userMessages, assistantMessages, toolsInvoked)
	fmt.Printf("  Tokens: %d in, %d out, %d total (%d cached)\n",
		app.transcript.TotalUsage.Input,
		app.transcript.TotalUsage.Output,
		app.transcript.TotalUsage.Input+app.transcript.TotalUsage.Output,
		app.transcript.TotalUsage.Cached)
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
