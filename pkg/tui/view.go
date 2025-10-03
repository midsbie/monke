package tui

import (
	"github.com/charmbracelet/lipgloss"
)

func keyToken(s string) string { return styleKey.Render(s) }

func helpItem(k, desc string) string {
	// e.g., [RET] submit
	return lipgloss.JoinHorizontal(lipgloss.Left,
		keyToken(k),
		styleHint.Render(" "+desc),
	)
}
