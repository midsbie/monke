package commands

import (
	"context"

	"github.com/midsbie/monke/internal/events"
)

// CustomCommandHandler creates a Handler for a user-defined custom command.
// When invoked, it submits the command's prompt text to the LLM.
func CustomCommandHandler(cmd CustomCommand) Handler {
	return func(ctx context.Context, args []string, d Deps) error {
		if d.OnSubmitPrompt == nil {
			return d.Bus.Publish(events.NewError(
				events.ErrorCodeUnknown,
				events.ErrorSourceSystem,
				"Custom commands are not supported in this mode.",
				"",
				nil,
			))
		}

		// Future: could support template variables here
		// For now, just submit the prompt as-is
		d.OnSubmitPrompt(cmd.Prompt)

		return nil
	}
}
