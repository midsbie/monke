package commands

import (
	"context"
	"time"

	"github.com/midsbie/monke/internal/events"
)

// History displays a UI-local description; the viewport already shows prior messages.
func History(_ context.Context, _ []string, d Deps) error {
	return d.Bus.Publish(events.SystemEvent{At: time.Now(), Text: "History is shown above. Use your terminal's scroll controls."})
}
