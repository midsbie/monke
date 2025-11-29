package commands

import (
	"context"
	"fmt"

	"github.com/midsbie/monke/internal/events"
)

// Workspace displays or changes the current workspace root directory.
func Workspace(ctx context.Context, args []string, d Deps) error {
	// Display current workspace
	if len(args) == 0 {
		if d.Workspace == nil {
			return d.Bus.Publish(events.NewError(
				events.ErrorCodeUnknown,
				events.ErrorSourceSystem,
				"Workspace is not initialized.",
				"",
				nil,
			))
		}

		return d.Bus.Publish(events.NewSystem(
			fmt.Sprintf("Current workspace: %s", d.Workspace.Root().Abs()),
		))
	}

	if len(args) != 1 {
		return &UserError{Public: "Usage: /workspace [path]"}
	}

	// Change workspace
	if d.OnWorkspaceChange == nil {
		return d.Bus.Publish(events.NewError(
			events.ErrorCodeUnknown,
			events.ErrorSourceSystem,
			"Workspace changes are not supported in this mode.",
			"",
			nil,
		))
	}

	newPath := args[0]
	if err := d.OnWorkspaceChange(ctx, newPath); err != nil {
		return NewUserError(
			fmt.Sprintf("Failed to change workspace to: %s", newPath),
			err,
			true,
		)
	}

	return d.Bus.Publish(events.NewSystem(
		fmt.Sprintf("Workspace changed to: %s\nContext cleared. Starting a new session.", newPath),
	))
}
