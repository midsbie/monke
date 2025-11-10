package tui

import (
	"log/slog"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// Root implements tea.Model, and is the UI orchestrator.
type Root struct {
	keymap KeyMap
	chat   tea.Model

	// Callbacks
	onQuit func() tea.Cmd
}

func NewRoot(chat *Chat, opts ...RootOption) *Root {
	m := &Root{
		keymap: DefaultKeyMap(),
		chat:   chat,
	}

	for _, o := range opts {
		o(m)
	}

	return m
}

type RootOption func(*Root)

func WithQuit(fn func() tea.Cmd) RootOption { return func(m *Root) { m.onQuit = fn } }

// Init initialises the UI on program load.
func (m *Root) Init() tea.Cmd { return m.chat.Init() }

// Update handles event and manages internal state.
func (m *Root) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keymap.Quit):
			return m, Dispatch(QuitMsg{})
		}

	case QuitMsg:
		if m.onQuit != nil {
			slog.Info("Quit message received")
			return m, m.onQuit()
		} else {
			slog.Warn("Quit message received but no handler set")
		}
	}

	var cmd tea.Cmd
	m.chat, cmd = m.chat.Update(msg)
	return m, cmd
}

// View applies and styling and handles rendering the view. It partly implements the tea.Model
// interface.
func (m *Root) View() string { return m.chat.View() }
