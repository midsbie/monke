package tui

import (
	"fmt"
	"strings"
)

// AuthModal holds state for a simple allow/deny modal.
type AuthModal struct {
	Title        string
	Preview      string
	DefaultAllow bool // if true, Enter allows; default false (deny)
}

func (m AuthModal) View() string {
	title := fmt.Sprintf("Authorize tool: %s", m.Title)
	body := m.Preview
	hint := "[y] allow   [n]/[Esc] deny   [Enter] confirm"
	if m.DefaultAllow {
		hint += " (default: allow)"
	} else {
		hint += " (default: deny)"
	}
	parts := []string{title, strings.Repeat("=", len(title)), body, "", hint}
	return strings.Join(parts, "\n")
}
