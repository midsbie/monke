package tui

import (
	"github.com/charmbracelet/bubbles/key"
)

// KeyMap holds key bindings for the TUI.
type KeyMap struct {
	WordBackward  key.Binding
	WordForward   key.Binding
	Submit        key.Binding
	InsertNewline key.Binding
	Quit          key.Binding
	Cancel        key.Binding
	HistoryPrev   key.Binding
	HistoryNext   key.Binding
}

func DefaultKeyMap() KeyMap {
	return KeyMap{
		WordBackward:  key.NewBinding(key.WithKeys("alt+b", "alt+left", "ctrl+left"), key.WithHelp("M-b", "")),
		WordForward:   key.NewBinding(key.WithKeys("alt+f", "alt+right", "ctrl+right"), key.WithHelp("C-f", "")),
		Submit:        key.NewBinding(key.WithKeys("enter"), key.WithHelp("RET", "")),
		InsertNewline: key.NewBinding(key.WithKeys("ctrl+j"), key.WithHelp("C-j", "")),
		Quit:          key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("C-c", "")),
		Cancel:        key.NewBinding(key.WithKeys("esc"), key.WithHelp("ESC", "")),
		HistoryPrev:   key.NewBinding(key.WithKeys("up"), key.WithHelp("↑", "")),
		HistoryNext:   key.NewBinding(key.WithKeys("down"), key.WithHelp("↓", "")),
	}
}
