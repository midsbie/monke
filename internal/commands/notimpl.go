package commands

import (
	"context"
)

// NotImplemented returns a handler that displays a fixed message.
func NotImplemented(msg string) Handler {
	return func(_ context.Context, _ []string, d Deps) error {
		d.UI.Error(msg)
		return nil
	}
}
