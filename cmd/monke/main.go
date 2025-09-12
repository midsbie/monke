package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/midsbie/monke/internal/llm"
	"github.com/midsbie/monke/internal/sigmon"
	"github.com/spf13/cobra"
)

var (
	version = "dev"
	commit  = "unknown"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type App struct {
	history   []Message
	sigCount  int
	llmClient *llm.Client
}

type Message interface {
	Role() Role
	Content() string
	TokensIn() int
	TokensOut() int
	CachedTokens() int
}

type UserMessage struct {
	content string
}

func (*UserMessage) Role() Role {
	return RoleUser
}

func (m *UserMessage) Content() string {
	return m.content
}

func (*UserMessage) TokensIn() int {
	return 0
}

func (*UserMessage) TokensOut() int {
	return 0
}

func (*UserMessage) CachedTokens() int {
	return 0
}

type AssistantMessage struct {
	response *llm.Response
}

func (*AssistantMessage) Role() Role {
	return RoleAssistant
}

func (m *AssistantMessage) Content() string {
	return m.response.Text
}

func (m *AssistantMessage) TokensIn() int {
	return m.response.Usage.Input
}

func (m *AssistantMessage) TokensOut() int {
	return m.response.Usage.Output
}

func (m *AssistantMessage) CachedTokens() int {
	return m.response.Usage.Cached
}

func main() {
	app := &App{}

	rootCmd := &cobra.Command{
		Use:   "monke",
		Short: "A code agent that helps with programming tasks",
		Long:  "Monke is a code agent that assists with programming queries",
		RunE:  app.run,
	}

	rootCmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("monke version %s (commit %s)\n", version, commit)
		},
	})

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func (app *App) run(cmd *cobra.Command, args []string) error {
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		return fmt.Errorf("DEEPSEEK_API_KEY environment variable is not set")
	}

	client, err := llm.NewDeepSeekClient(apiKey)
	if err != nil {
		return fmt.Errorf("failed to create LLM client: %w", err)
	}

	app.llmClient = client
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

	userMsg := &UserMessage{
		content: input,
	}
	app.history = append(app.history, userMsg)

	llmMessages := make([]llm.Message, 0, len(app.history)-1) // exclude the just-added message
	for i := 0; i < len(app.history)-1; i++ {
		msg := app.history[i]
		llmMessages = append(llmMessages, llm.Message{
			Role:    string(msg.Role()),
			Content: msg.Content(),
		})
	}

	llmMessages = append(llmMessages, llm.Message{
		Role:    "user",
		Content: input,
	})

	response, err := app.llmClient.Generate(ctx, llmMessages, nil)
	if err != nil {
		return fmt.Errorf("Error encountered generating response: %w", err)
	}

	assistantMsg := &AssistantMessage{
		response: response,
	}
	app.history = append(app.history, assistantMsg)

	fmt.Println(response.Text)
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
	case "/clear", "/new", "/reset":
		app.clearHistory()
		fmt.Println("Context cleared.")
	case "/quit", "/q", "/exit":
		fmt.Println("Goodbye!")
		return fmt.Errorf("quit")
	case "/history":
		app.showHistory()
	case "/stats":
		app.showStats()
	default:
		fmt.Printf("Unknown command: %s\nType /help for available commands.\n", cmd)
	}

	return nil
}

func (app *App) showHelp() {
	fmt.Println("Available commands:")
	fmt.Println("  /help          - Show this help message")
	fmt.Println("  /clear         - Clear current context (aliases: /new, /reset)")
	fmt.Println("  /quit          - Exit the application (aliases: /q, /exit)")
	fmt.Println("  /history       - Show conversation history")
	fmt.Println("  /stats         - Show token usage statistics")
	fmt.Println()
	fmt.Println("Multi-line input: End lines with \\ to continue on next line")
	fmt.Println("Regular input: Just type your questions or requests")
}

func (app *App) clearHistory() {
	app.history = nil
}

func (app *App) showHistory() {
	if len(app.history) < 1 {
		fmt.Println("No conversation history yet.")
		return
	}

	fmt.Println("Conversation History:")
	fmt.Println(strings.Repeat("-", 50))

	for i, msg := range app.history {
		prefix := (func() string {
			if msg.Role() == "assistant" {
				return "> "
			}

			return "< "
		})()

		fmt.Printf("%d. %s %s: %s\n", i+1, prefix, msg.Role(), msg.Content())
		tin := msg.TokensIn()
		tout := msg.TokensOut()
		tcached := msg.CachedTokens()
		if tin > 0 || tout > 0 {
			fmt.Printf("   Tokens: in=%d (cached=%d), out=%d\n", tin, tcached, tout)
		}
		fmt.Println()
	}
}

func (app *App) showStats() {
	if len(app.history) < 1 {
		fmt.Println("No statistics yet.")
		return
	}

	var totalTokensIn, totalTokensOut int
	userMessages := 0
	assistantMessages := 0

	for _, msg := range app.history {
		totalTokensIn += msg.TokensIn()
		totalTokensOut += msg.TokensOut()

		// Could just count user messages and subtract from len
		switch msg.Role() {
		case "user":
			userMessages++

		case "assistant":
			assistantMessages++
		}
	}

	fmt.Printf("Usage Statistics:\n")
	fmt.Printf("  Messages: %d total (%d user, %d assistant)\n", len(app.history), userMessages, assistantMessages)
	fmt.Printf("  Tokens: %d in, %d out, %d total\n", totalTokensIn, totalTokensOut, totalTokensIn+totalTokensOut)
}
