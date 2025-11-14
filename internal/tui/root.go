package tui

import (
	"log/slog"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// Root implements tea.Model, and is the UI orchestrator.
type Root struct {
	keymap  KeyMap
	stats   tea.Model
	chat    tea.Model
	hintBar tea.Model

	// Callbacks
	onQuit func() tea.Cmd
}

func NewRoot(chat *Chat, opts ...RootOption) *Root {
	m := &Root{
		keymap:  DefaultKeyMap(),
		stats:   NewStatsBar(),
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

func (m *Root) Init() tea.Cmd {
	return tea.Batch(m.stats.Init(), m.hintBar.Init(), m.chat.Init())
}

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

	cb := NewCmdBuilder()
	cb.Collect(func() (cmd tea.Cmd) {
		m.stats, cmd = m.stats.Update(msg)
		return cmd
	})
	cb.Collect(func() (cmd tea.Cmd) {
		m.chat, cmd = m.chat.Update(msg)
		return cmd
	})
	cb.Collect(func() (cmd tea.Cmd) {
		m.hintBar, cmd = m.hintBar.Update(msg)
		return cmd
	})
	return m, cb.Batch()
}

func (m *Root) View() string {
	return RenderVertical(m.stats.View(), m.chat.View(), m.hintBar.View())
}
