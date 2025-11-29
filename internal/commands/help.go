package commands

import (
	"context"

	"github.com/midsbie/monke/internal/events"
)

// Help displays available commands.
func Help(_ context.Context, _ []string, d Deps) error {
	help := "Available commands:\n" +
		"  /help           - Show this help message\n" +
		"  /clear          - Clear current context (aliases: /new, /reset)\n" +
		"  /quit           - Exit the application (aliases: /q, /exit)\n" +
		"  /workspace      - Show current workspace or change it (alias: /ws)\n" +
		"  /prompts        - List all available prompts\n" +
		"  /prompts reload - Reload prompts from files"

	// Add custom commands if any
	if len(d.CustomCommands) > 0 {
		help += "\n\nCustom commands:"
		for _, cmd := range d.CustomCommands {
			aliases := ""
			if len(cmd.Aliases) > 0 {
				aliases = " (aliases: /" + joinAliases(cmd.Aliases) + ")"
			}
			desc := cmd.Description
			if desc == "" {
				desc = "User-defined command"
			}
			help += "\n  /" + cmd.Name + padToColumn(cmd.Name, 13) + " - " + desc + aliases
		}
	}

	return d.Bus.Publish(events.NewSystem(help))
}

// joinAliases joins a list of aliases with ", /"
func joinAliases(aliases []string) string {
	if len(aliases) == 0 {
		return ""
	}
	result := aliases[0]
	for i := 1; i < len(aliases); i++ {
		result += ", /" + aliases[i]
	}
	return result
}

// padToColumn adds spaces to pad a string to a specific column width
func padToColumn(s string, width int) string {
	if len(s) >= width {
		return ""
	}
	return spaces(width - len(s))
}

// spaces returns a string of n spaces
func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	result := make([]byte, n)
	for i := range result {
		result[i] = ' '
	}
	return string(result)
}
