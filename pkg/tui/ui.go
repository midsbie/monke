package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	overlay "github.com/rmhubbert/bubbletea-overlay"
	"github.com/rs/zerolog/log"
)

// UI implements tea.Model, and manages the browser UI.
type UI struct {
	width, height int

	body  tea.Model
	frame tea.Model
	stack tea.Model

	// Callbacks
	onQuit func() tea.Cmd
}

func NewUI(body *Body, opts ...UIOption) *UI {
	m := &UI{
		body: body,
	}

	for _, o := range opts {
		o(m)
	}

	return m
}

type UIOption func(*UI)

func WithQuit(fn func() tea.Cmd) UIOption { return func(m *UI) { m.onQuit = fn } }

// Init initialises the UI on program load. It partly implements the tea.Model interface.
func (m *UI) Init() tea.Cmd {
	return nil
}

// Update handles event and manages internal state. It partly implements the tea.Model interface.
func (m *UI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cb := NewCmdBuilder()

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		log.Debug().Int("w", msg.Width).Int("h", msg.Height).Msg("Window size changed")
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, Dispatch(QuitMsg{})
		}

	case QuitMsg:
		log.Debug().Msg("Quit message received")
		if m.onQuit != nil {
			return m, m.onQuit()
		}

	case ModalChangeMsg:
		log.Debug().Bool("modal", msg.Modal).Msg("Modal state changed")
		if !msg.Modal {
			m.stack = nil
		}

	case ToolAuthRequestMsg:
		log.Debug().Str("tool", msg.Name).Msg("Authorization requested from user")

		modal := NewAuthModal(msg.Name, msg.Preview, false, WithAuth(msg.OnAuth))
		m.frame = NewFrame(modal)
		m.stack = overlay.New(
			m.frame,
			m.body,
			overlay.Center,
			overlay.Center,
			0,
			0,
		)

		cb.Append(
			Dispatch(tea.WindowSizeMsg{Width: m.width, Height: m.height}),
			Dispatch(ModalChangeMsg{Modal: true}),
		)

	case ToolAuthResultMsg:
		log.Debug().Bool("allowed", msg.Allowed).Msg("Authorization result received")
		return m, nil
	}

	cb.Collect(func() (cmd tea.Cmd) {
		m.body, cmd = m.body.Update(msg)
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

	return m.body.View()
}
