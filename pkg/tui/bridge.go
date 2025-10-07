package tui

import tea "github.com/charmbracelet/bubbletea"

// Bridge helpers for sending into the program.

func SendToolAuthRequest(p *tea.Program, name, preview string, onAuth func(allowed bool) tea.Cmd) {
	if p != nil {
		p.Send(ToolAuthRequestMsg{Name: name, Preview: preview, OnAuth: onAuth})
	}
}
