package tui

import (
	"github.com/charmbracelet/bubbles/key"
)

// KeyMap holds key bindings for the TUI.
type KeyMap struct {
	Submit  key.Binding
	Newline key.Binding
	Quit    key.Binding
	Cancel  key.Binding
}

func DefaultKeyMap() KeyMap {
	return KeyMap{
		Submit:  key.NewBinding(key.WithKeys("enter")),
		Newline: key.NewBinding(key.WithKeys("ctrl+j")),
		Quit:    key.NewBinding(key.WithKeys("ctrl+c")),
		Cancel:  key.NewBinding(key.WithKeys("esc")),
	}
}
