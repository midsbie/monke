package commands

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/midsbie/monke/internal/events"
)

// Prompts handles `/prompts` and subcommands like `reload`.
func Prompts(_ context.Context, args []string, d Deps) error {
	if len(args) > 0 && args[0] == "reload" {
		d.Prompts.Reload()
		return d.Bus.Publish(events.SystemEvent{At: time.Now(), Text: "Prompts reloaded from files."})
	}

	list, err := d.Prompts.List()
	if err != nil {
		return d.Bus.Publish(events.ErrorEvent{At: time.Now(), Message: err.Error(), Code: events.ErrorCodeUnknown})
	}

	if len(list) == 0 {
		return d.Bus.Publish(events.SystemEvent{At: time.Now(), Text: "No prompts available."})
	}

	b := strings.Builder{}
	b.WriteString("Available prompts:\n")
	b.WriteString(strings.Repeat("-", 50) + "\n")
	for _, p := range list {
		source := "embedded"
		if !p.IsEmbedded {
			source = "custom"
		}
		line := fmt.Sprintf("  %s (%s)", p.Name, source)
		if p.Description != "" {
			line += fmt.Sprintf(" - %s", p.Description)
		}
		b.WriteString(line + "\n")
	}
	if promptsDir := os.Getenv("MONKE_PROMPTS_DIR"); promptsDir != "" {
		b.WriteString(fmt.Sprintf("\nCustom prompts directory: %s\n", promptsDir))
	} else {
		b.WriteString("\nSet MONKE_PROMPTS_DIR to use custom prompts.\n")
	}

	return d.Bus.Publish(events.SystemEvent{At: time.Now(), Text: b.String()})
}
