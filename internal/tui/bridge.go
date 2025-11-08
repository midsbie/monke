package tui

import tea "github.com/charmbracelet/bubbletea"

func SendBeginTurn(p *tea.Program) {
	if p != nil {
		p.Send(BeginTurnMsg{})
	}
}

func SendEndTurn(p *tea.Program) {
	if p != nil {
		p.Send(EndTurnMsg{})
	}
}

// SendToolAuthRequest sends a tool authorization request message to the TUI program.
func SendToolAuthRequest(p *tea.Program, name, preview string, onAuth func(allowed bool) tea.Cmd) {
	if p != nil {
		p.Send(ToolAuthRequestMsg{Name: name, Preview: preview, OnAuth: onAuth})
	}
}

// CloseModal sends a message to close any open modal in the TUI program.
func CloseModal(p *tea.Program) {
	if p != nil {
		p.Send(ModalChangeMsg{Modal: false})
	}
}
