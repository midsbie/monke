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
	view := fmt.Sprintf("[m:%s][a:%s][t:%s]  [i:%s][o:%s][c:%s]",
		fmtNum(sb.usage.messages.User), fmtNum(sb.usage.messages.Assistant), fmtNum(sb.usage.messages.Tools),
		fmtNum(sb.usage.tokens.Input), fmtNum(sb.usage.tokens.Output), fmtNum(sb.usage.tokens.Cached),
	)
	sb.view = styleHeader.Render(view)
}

// fmtNum formats an integer in a compact, human-friendly way:
//   - < 1,000: exact number (234)
//   - 1K-9.9K: 1 decimal (1.2K)
//   - 10K-999K: no decimals (12K, 123K)
//   - ≥ 1M: 2 decimals (1.23M)
func fmtNum(n int) string {
	if n < 0 {
		return "-" + fmtNum(-n)
	}
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	if n < 10000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000.0)
	}
	if n < 1000000 {
		return fmt.Sprintf("%dK", n/1000)
	}
	return fmt.Sprintf("%.2fM", float64(n)/1000000.0)
}
