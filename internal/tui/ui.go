package tui

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	overlay "github.com/rmhubbert/bubbletea-overlay"
	"log/slog"
)

// UI implements tea.Model, and manages the browser UI.
type UI struct {
	width, height int
	keymap        KeyMap

	chat  tea.Model
	frame tea.Model
	stack tea.Model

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
	cb := NewCmdBuilder()

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		slog.Debug("Window size changed", "w", msg.Width, "h", msg.Height)
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keymap.Quit):
			return m, Dispatch(QuitMsg{})
		}

	case QuitMsg:
		slog.Debug("Quit message received")
		if m.onQuit != nil {
			return m, m.onQuit()
		}

	case ModalChangeMsg:
		slog.Debug("Modal state changed", "modal", msg.Modal)
		if !msg.Modal {
			m.stack = nil
		}

	case ToolAuthRequestMsg:
		slog.Debug("Authorization requested from user", "tool", msg.Name)

		modal := NewAuthModal(msg.Name, msg.Preview, false, WithAuth(msg.OnAuth))
		m.frame = NewFrame(modal)
		m.stack = overlay.New(
			m.frame,
			m.chat,
			overlay.Center,
			overlay.Center,
			0,
			0,
		)

		cb.Append(
			Dispatch(tea.WindowSizeMsg{Width: m.width, Height: m.height}),
			Dispatch(ModalChangeMsg{Modal: true}),
		)

	}

	cb.Collect(func() (cmd tea.Cmd) {
		m.chat, cmd = m.chat.Update(msg)
		return cmd
	})

	if m.frame != nil {
		cb.Collect(func() (cmd tea.Cmd) {
			m.frame, cmd = m.frame.Update(msg)
			return cmd
		})
	}

	return m, cb.Batch()
}

// View applies and styling and handles rendering the view. It partly implements the tea.Model
// interface.
func (m *UI) View() string {
	if m.stack != nil {
		return m.stack.View()
	}

	return m.chat.View()
}
