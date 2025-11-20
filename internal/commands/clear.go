package commands

import (
	"context"

	"github.com/midsbie/monke/internal/events"
)

// Clear resets the current client context and starts a new session.
func Clear(ctx context.Context, _ []string, d Deps) error {
	if d.OnClear == nil {
		return d.Bus.Publish(events.NewError(
			events.ErrorCodeUnknown,
			events.ErrorSourceSystem,
			"Clear is not supported in this mode.",
			"",
			nil,
		))
	}

	if err := d.OnClear(ctx); err != nil {
		return NewUserError("Failed to clear session.", err, true)
	}

	return d.Bus.Publish(events.NewSystem(
		"Context cleared. Starting a new session.",
	))
}
