package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/sigmon"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/spf13/cobra"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type App struct {
	transcript   chat.Transcript
	sigCount     int
	agent        *agent.Agent
	promptLoader *prompts.Loader
}

func (app *App) run(cmd *cobra.Command, args []string) error {
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		return fmt.Errorf("DEEPSEEK_API_KEY environment variable is not set")
	}

	promptsDir := os.Getenv("MONKE_PROMPTS_DIR")
	app.promptLoader = prompts.NewLoader(promptsDir)

	// Workspace sandbox: use the CWD at startup as the workspace root (MVP decision)
	ws, err := workspace.NewFromCWD()
	if err != nil {
		return fmt.Errorf("failed to initialize workspace: %w", err)
	}

	modelClient, err := modelclient.NewDeepSeekClient(&config.ProviderConfig{
		APIKey: apiKey,
		Model: (func() string {
			if modelName != "" {
				return modelName
			}
			return "deepseek-chat"
		})(),
	})
	if err != nil {
		return fmt.Errorf("failed to create model client: %w", err)
	}

	toolRegistry, err := tools.NewDefaultRegistry(ws)
	if err != nil {
		return fmt.Errorf("failed to create tool registry: %w", err)
	}

	agcfg := &agent.Config{
		MaxRounds: maxToolRounds,
	}
	app.agent = agent.NewAgent(modelClient, toolRegistry, app.promptLoader, agcfg)
	fmt.Println("Welcome to Monke - Your Code Agent!")
	fmt.Println("Connected to DeepSeek! Ready to help with your code.")

	fmt.Println("What would you like to do today?")
	fmt.Println("Type /help for available commands or just start asking questions.")
	fmt.Println()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mon := sigmon.NewSignalMonitor()
	sigEvents := mon.Run(ctx)

	go func() {
		for e := range sigEvents {
			switch e {
			case sigmon.FirstInterrupt:
				fmt.Println("\n(Hit ^C again to quit)")
			case sigmon.Terminate:
				fmt.Println("\nGoodbye!")
				cancel()
				os.Exit(0)
			}
		}
	}()

	reader := bufio.NewReader(os.Stdin)
	eofArmed := false

	for {
		mon.Reset()
		fmt.Print("> ")

		var input strings.Builder

		for {
			line, err := reader.ReadString('\n')
			if err == io.EOF {
				trimmed := strings.TrimRight(line, "\r\n")

				// Submit if user typed something then hit ^D
				if len(trimmed) > 0 {
					input.WriteString(trimmed)
					break
				}

				// Double-tap empty ^D quits
				if !eofArmed {
					eofArmed = true
					fmt.Println("\n(Hit ^D again to quit)")
					continue
				}

				fmt.Println("\nGoodbye!")
				return nil
			}
			if err != nil {
				return fmt.Errorf("read error: %w", err)
			}

			line = strings.TrimRight(line, "\r\n")

			// Handle multi-line continuation with trailing backslash
			if strings.HasSuffix(line, "\\") {
				input.WriteString(strings.TrimSuffix(line, "\\"))
				input.WriteString("\n")
				fmt.Print("... ")
				continue
			}

			input.WriteString(line)
			break
		}

		eofArmed = false

		userInput := strings.TrimSpace(input.String())
		if userInput == "" {
			continue
		}

		if err := app.handleInput(ctx, userInput); err != nil {
			if err.Error() == "quit" {
				return nil
			}
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
	}
}

func (app *App) handleInput(ctx context.Context, input string) error {
	if strings.HasPrefix(input, "/") {
		return app.handleCommand(input)
	}

	user := chat.NewUserMessage(chat.GenerateTurnID(), input, time.Now())
	app.transcript.Append(user)

	msgs := app.transcript.Context()
	stream, err := app.agent.StreamWithToolExecution(ctx, msgs)

	for ev := range stream.C {
		switch ev.Kind {
		case agent.EventAssistantMessage:
			fmt.Println(modelclient.TextFromMessage(ev.Message))

			m := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: ev.Message,
				Meta: chat.Meta{CreatedAt: ev.At},
			}
			fmt.Println(m.Text())

		case agent.EventToolCallStart:
			var (
				approved bool
				perr     error
			)
			preview, perr := ev.ToolProvider.Preview(ctx, ev.ToolArgs)
			if perr == nil {
				// Ask for explicit authorization before allowing tool execution to proceed.
				// prov, args, err := app.
				fmt.Printf("\nTool requested: %s\n%s\n", ev.ToolProvider.HumanName(), preview)
				approved, perr = promptYesNo(
					os.Stdin, os.Stdout,
					fmt.Sprintf("Allow tool '%s' to run? [y/N]: ", ev.ToolProvider.HumanName()))
			}

			authResult := agent.AuthorizationResult{
				Approved: approved && perr == nil,
			}
			switch {
			case perr != nil:
				authResult.Reason = "input error"
				fmt.Println("[Tool denied due to input error]")
			case !approved:
				fmt.Println("[Tool denied by user]")
			default:
				fmt.Printf("[Tool authorized: %s]\n", ev.ToolName)
			}

			select {
			case ev.AuthorizeCh <- authResult:
			case <-ctx.Done():
				return fmt.Errorf("context cancelled")
			}

		case agent.EventToolResult:
			tool := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: ev.Message, // role == schema.Tool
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

		case agent.EventUsageUpdate:
			fmt.Printf("\n[Usage: in=%d (cached=%d), out=%d]\n",
				ev.Usage.Input, ev.Usage.Cached, ev.Usage.Output)

		case agent.EventTerminated:
			// do nothing: final response comes from Wait()

		case agent.EventError:
			return fmt.Errorf("stream error: %w", ev.Err)
		}
	}

	_, err = stream.Wait()
	if err != nil {
		return err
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
		app.showHelp()
		return nil
	case "/clear", "/new", "/reset":
		app.clearHistory()
		fmt.Println("Context cleared.")
		return nil
	case "/quit", "/q", "/exit":
		fmt.Println("Goodbye!")
		return fmt.Errorf("quit")
	case "/history":
		app.showHistory()
		return nil
	case "/stats":
		app.showStats()
		return nil
	case "/prompts":
		if len(parts) < 1 {
			app.listPrompts()
			return nil
		}

		switch parts[1] {
		case "reload":
			app.reloadPrompts()
			return nil
		}
	}

	fmt.Printf("Unknown command: %s\nType /help for available commands.\n", cmd)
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
		return
	}

	if len(prompts) == 0 {
		fmt.Println("No prompts available.")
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
	fmt.Println("Use '/prompt <name>' to view a specific prompt.")
	if promptsDir := os.Getenv("MONKE_PROMPTS_DIR"); promptsDir != "" {
		fmt.Printf("Custom prompts directory: %s\n", promptsDir)
	} else {
		fmt.Println("Set MONKE_PROMPTS_DIR to use custom prompts.")
	}
}

func (app *App) reloadPrompts() {
	app.promptLoader.Reload()
	fmt.Println("Prompts reloaded from files.")
}

// promptYesNo reads a single line from r and returns true only for explicit yes.
// Accepts: "y", "Y", "yes", "YES", "Yes". Anything else => false.
// It writes the prompt to w and does not loop; empty input => false.
func promptYesNo(r io.Reader, w io.Writer, prompt string) (bool, error) {
	if _, err := fmt.Fprint(w, prompt); err != nil {
		return false, err
	}
	br := bufio.NewReader(r)
	line, err := br.ReadString('\n')
	if err != nil {
		// If the user hit EOF (^D) after seeing the prompt, treat as denial.
		if err == io.EOF && len(line) == 0 {
			return false, nil
		}
		// If partial line then EOF, still evaluate the partial line.
		if err != nil && err != io.EOF {
			return false, err
		}
	}
	ans := strings.TrimSpace(line)
	switch strings.ToLower(ans) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}
