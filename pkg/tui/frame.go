package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Modal interface {
	tea.Model

	Title() string
}

// Model implements tea.Model, and manages the browser UI.
type Frame struct {
	width  int
	height int
	modal  Modal
}

func NewFrame(modal Modal) *Frame {
	return &Frame{
		modal: modal,
	}
}

// Init initialises the Model on program load. It partly implements the tea.Model interface.
func (m *Frame) Init() tea.Cmd {
	return nil
}

// Update handles event and manages internal state. It partly implements the tea.Model interface.
func (m *Frame) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = t.Width
		m.height = t.Height
	}

	return m.modal.Update(msg)
}

// View applies and styling and handles rendering the view. It partly implements the tea.Model
// interface.
func (m *Frame) View() string {
	title := styleModalTitle.Render(m.modal.Title()) + "\n"
	content := m.modal.View()
	layout := lipgloss.JoinVertical(lipgloss.Left, title, content)
	return styleModalFrame.Render(layout)
}
