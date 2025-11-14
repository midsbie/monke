package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/types"
)

type StatsBar struct {
	view  string
	usage struct {
		tokens   types.TokenUsage
		messages types.MessageCounters
	}
}

func NewStatsBar() *StatsBar {
	return &StatsBar{}
}

func (m *StatsBar) Init() tea.Cmd {
	return nil
}

func (m *StatsBar) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case SetUsageMsg:
		m.SetUsage(t.Tokens, t.Messages)
	}
	return m, nil
}

func (m *StatsBar) View() string {
	return m.view
}

// SetUsage sets token usage and message counts.
func (m *StatsBar) SetUsage(tokens types.TokenUsage, messages types.MessageCounters) {
	m.usage.tokens = tokens
	m.usage.messages = messages
	m.render()
}

func (m *StatsBar) render() {
	view := fmt.Sprintf("[m:%d][a:%d][t:%d]  [i:%d][o:%d][c:%d]",
		m.usage.messages.User, m.usage.messages.Assistant, m.usage.messages.Tools,
		m.usage.tokens.Input, m.usage.tokens.Output, m.usage.tokens.Cached,
	)
	m.view = styleHeader.Render(view)
}
