package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func ellipsisLines(s string, maxLines int) (out string, clamped bool) {
	if maxLines <= 0 {
		return "", false
	}

	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= maxLines {
		return s, false
	}

	return strings.Join(lines[:maxLines], "\n") + "\n…", true
}

func keyToken(s string) string { return styleKey.Render(s) }

// prettyKey maps logical names to nicer glyphs.
// Accepts common inputs like "UP", "DOWN", "LEFT", "RIGHT", "S-TAB", "shift+tab".
func prettyKey(k string) string {
	switch strings.ToLower(k) {
	case "up", "↑":
		return "↑"
	case "down", "↓":
		return "↓"
	case "left", "←":
		return "←"
	case "right", "→":
		return "→"
	case "tab":
		return "TAB"
	case "s-tab", "shift+tab", "shift-tab":
		return "S-TAB"
	case "ret", "enter":
		return "RET"
	case "esc", "escape":
		return "ESC"
	case "c-j", "ctrl+j", "ctrl-j":
		return "C-j"
	case "c-c", "ctrl+c", "ctrl-c":
		return "C-c"
	default:
		return k
	}
}

// helpItem renders a single key + description (kept for compatibility).
func helpItem(k, desc string) string {
	return lipgloss.JoinHorizontal(lipgloss.Left,
		keyToken(prettyKey(k)),
		styleHint.Render(" "+desc),
	)
}

// helpCombo renders multiple keys for the same description,
// highlighting only keys, separators and desc use hint style.
func helpCombo(keys []string, desc string) string {
	if len(keys) == 0 {
		return styleHint.Render(desc)
	}

	parts := make([]string, 0, len(keys)*2+1)
	for i, k := range keys {
		if i > 0 {
			parts = append(parts, styleHint.Render("/"))
		}
		parts = append(parts, keyToken(prettyKey(k)))
	}

	parts = append(parts, styleHint.Render(" "+desc))
	return lipgloss.JoinHorizontal(lipgloss.Left, parts...)
}

func helpListKey(key string) string {
	return lipgloss.JoinHorizontal(
		lipgloss.Left, styleHint.Render("["), keyToken(prettyKey(key)), styleHint.Render("]"))
}

func listOption(key, desc string, selected bool) string {
	var style lipgloss.Style
	if selected {
		style = styleOptionActive
	} else {
		style = styleOption
	}

	return lipgloss.JoinHorizontal(lipgloss.Left,
		helpListKey(key),
		" ",
		style.Render(desc),
	)
}
