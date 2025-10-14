package commands

import (
	"context"
	"github.com/midsbie/monke/pkg/transcript"
	"time"
)

// History displays a UI-local description; the viewport already shows prior messages.
func History(_ context.Context, _ []string, d Deps) error {
	d.Store.Append(transcript.System{At: time.Now(), Text: "History is shown above. Use your terminal's scroll controls."})
	return nil
}
