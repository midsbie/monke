package tui

import (
	"log/slog"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// UI implements tea.Model, and manages the browser UI.
type UI struct {
	keymap KeyMap
	chat   tea.Model

	// Callbacks
	onQuit func() tea.Cmd
}

func NewUI(chat *ChatView, opts ...UIOption) *UI {
	m := &UI{
		keymap: DefaultKeyMap(),
		chat:   chat,
	}

	for _, o := range opts {
		o(m)
	}

	return m
}

type UIOption func(*UI)

func WithQuit(fn func() tea.Cmd) UIOption { return func(m *UI) { m.onQuit = fn } }

// Init initialises the UI on program load.
func (m *UI) Init() tea.Cmd { return m.chat.Init() }

// Update handles event and manages internal state.
func (m *UI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
func (m *UI) View() string { return m.chat.View() }
