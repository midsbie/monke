package tui

import (
	"log/slog"

	tea "github.com/charmbracelet/bubbletea"
)

// Root implements tea.Model, and is the UI orchestrator.
type Root struct {
	chat    tea.Model
	hintBar tea.Model

	// Callbacks
	onQuit func() tea.Cmd
}

func NewRoot(chat *Chat, opts ...RootOption) *Root {
	m := &Root{
		chat:    chat,
		hintBar: NewHintBar(),
	}

	for _, o := range opts {
		o(m)
	}

	return m
}

type RootOption func(*Root)

func WithQuit(fn func() tea.Cmd) RootOption { return func(m *Root) { m.onQuit = fn } }

func (r *Root) Init() tea.Cmd {
	return tea.Batch(r.hintBar.Init(), r.chat.Init())
}

func (r *Root) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case QuitMsg:
		if r.onQuit != nil {
			slog.Info("Quit message received")
			return r, r.onQuit()
		} else {
			slog.Warn("Quit message received but no handler set")
		}
	}

	cb := NewCmdBuilder()
	cb.Collect(func() (cmd tea.Cmd) {
		r.chat, cmd = r.chat.Update(msg)
		return cmd
	})
	cb.Collect(func() (cmd tea.Cmd) {
		r.hintBar, cmd = r.hintBar.Update(msg)
		return cmd
	})
	return r, cb.Batch()
}

func (r *Root) View() string {
	return RenderVertical(r.chat.View(), r.hintBar.View())
}
