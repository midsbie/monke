package commands

import (
	"context"
	"github.com/midsbie/monke/internal/transcript"
	"time"
)

// Help displays available commands.
func Help(_ context.Context, _ []string, d Deps) error {
	d.Store.Append(transcript.System{At: time.Now(), Text: "Available commands:\n" +
		"  /help           - Show this help message\n" +
		"  /clear          - Clear current context (aliases: /new, /reset)\n" +
		"  /quit           - Exit the application (aliases: /q, /exit)\n" +
		"  /history        - Show conversation history\n" +
		"  /stats          - Show token usage statistics\n" +
		"  /prompts        - List all available prompts\n" +
		"  /prompts reload - Reload prompts from files\n\n" +
		"Multi-line input: Ctrl+J for newline"})
	return nil
}
