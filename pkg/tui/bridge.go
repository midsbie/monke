package tui

import tea "github.com/charmbracelet/bubbletea"

// Bridge helpers for sending into the program.

func SendText(p *tea.Program, s string) {
	if p != nil {
		p.Send(AgentTextChunkMsg{Text: s})
	}
}

func SendError(p *tea.Program, err error) {
	if p != nil {
		p.Send(ErrorMsg{Err: err})
	}
}

func SendUsage(p *tea.Program, in, out, cached int) {
	if p != nil {
		p.Send(UsageMsg{In: in, Out: out, Cached: cached})
	}
}

func SendToolStart(p *tea.Program, name, preview string) {
	if p != nil {
		p.Send(ToolStartMsg{Name: name, Preview: preview})
	}
}

func SendToolEnd(p *tea.Program, name, summary string, ms int64, metrics map[string]int) {
	if p != nil {
		p.Send(ToolEndMsg{Name: name, Summary: summary, Ms: ms, Metrics: metrics})
	}
}
