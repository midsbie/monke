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

func (sb *StatsBar) Init() tea.Cmd {
	return nil
}

func (sb *StatsBar) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case SetUsageMsg:
		sb.SetUsage(t.Tokens, t.Messages)
	}
	return sb, nil
}

func (sb *StatsBar) View() string {
	return sb.view
}

// SetUsage sets token usage and message counts.
func (sb *StatsBar) SetUsage(tokens types.TokenUsage, messages types.MessageCounters) {
	sb.usage.tokens = tokens
	sb.usage.messages = messages
	sb.render()
}

func (sb *StatsBar) render() {
	view := fmt.Sprintf("[m:%d][a:%d][t:%d]  [i:%d][o:%d][c:%d]",
		sb.usage.messages.User, sb.usage.messages.Assistant, sb.usage.messages.Tools,
		sb.usage.tokens.Input, sb.usage.tokens.Output, sb.usage.tokens.Cached,
	)
	sb.view = styleHeader.Render(view)
}
