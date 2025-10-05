package tui

import tea "github.com/charmbracelet/bubbletea"

// Bridge helpers for sending into the program.

func SendText(p *tea.Program, s string) {
	if p != nil {
		p.Send(AgentTextChunkMsg{Text: s})
	}
}

func SendTextDone(p *tea.Program) {
	if p != nil {
		p.Send(AgentTextDoneMsg{})
	}
}

func SendError(p *tea.Program, err string) {
	if p != nil {
		p.Send(ErrorMsg{Err: err})
	}
}

func SendUsage(p *tea.Program, in, out, cached int) {
	if p != nil {
		p.Send(UsageMsg{In: in, Out: out, Cached: cached})
	}
}

func SendToolStart(p *tea.Program, corrID, name, preview string) {
	if p != nil {
		p.Send(ToolStartMsg{CorrID: corrID, Name: name, Preview: preview})
	}
}

func SendToolEnd(p *tea.Program, corrID, name, summary string, ms int64, metrics map[string]int) {
	if p != nil {
		p.Send(ToolEndMsg{CorrID: corrID, Name: name, Summary: summary, Ms: ms, Metrics: metrics})
	}
}

func SendSpinnerStart(p *tea.Program) {
	if p != nil {
		p.Send(SpinnerStartMsg{})
	}
}

func SendSpinnerStop(p *tea.Program) {
	if p != nil {
		p.Send(SpinnerStopMsg{})
	}
}

func SendToolAuthRequest(p *tea.Program, name, preview string, onAuth func(allowed bool) tea.Cmd) {
	if p != nil {
		p.Send(ToolAuthRequestMsg{Name: name, Preview: preview, OnAuth: onAuth})
	}
}

func SendStatus(p *tea.Program, header, status, footer string) {
	if p != nil {
		p.Send(StatusMsg{Header: header, Status: status, Footer: footer})
	}
}

func SendSystem(p *tea.Program, text string) {
	if p != nil {
		p.Send(SystemMsg{Text: text})
	}
}
