package commands

import (
	"context"

	"github.com/midsbie/monke/internal/events"
)

// NotImplemented returns a handler that displays a fixed message.
func NotImplemented(msg string) Handler {
	return func(_ context.Context, _ []string, d Deps) error {
		return d.Bus.Publish(events.NewError(
			events.ErrorCodeUnknown,
			events.ErrorSourceSystem,
			msg,
			"",
			nil,
		))
	}
}
