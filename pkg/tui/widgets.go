package tui

import (
	"strings"
)

// drawModal overlays a modal over the base view by appending the modal body
// with spacing; simple approach suitable for now.
func drawModal(base, modal string) string {
	// Add a blank line, a separator, and the modal content.
	sep := strings.Repeat("─", 20)
	return base + "\n\n" + sep + "\n" + modal + "\n" + sep
}
