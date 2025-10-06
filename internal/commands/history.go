package commands

import "context"

// History displays a UI-local description; the viewport already shows prior messages.
func History(_ context.Context, _ []string, d Deps) error {
	d.UI.System("History is shown above. Use your terminal's scroll controls.")
	return nil
}
