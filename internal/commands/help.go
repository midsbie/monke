package commands

import (
	"context"
	"time"

	"github.com/midsbie/monke/internal/events"
)

// Help displays available commands.
func Help(_ context.Context, _ []string, d Deps) error {
	return d.Bus.Publish(events.SystemEvent{At: time.Now(), Text: "Available commands:\n" +
		"  /help           - Show this help message\n" +
		"  /clear          - Clear current context (aliases: /new, /reset)\n" +
		"  /quit           - Exit the application (aliases: /q, /exit)\n" +
		"  /history        - Show conversation history\n" +
		"  /stats          - Show token usage statistics\n" +
		"  /prompts        - List all available prompts\n" +
		"  /prompts reload - Reload prompts from files\n\n" +
		"Multi-line input: Ctrl+J for newline"})
}
