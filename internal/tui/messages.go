package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// Messages used by the TUI runtime.

type (
	BeginTurnMsg struct{}
	EndTurnMsg   struct{}

	ToolAuthRequestMsg struct {
		Name, Preview string
		OnAuth        func(allowed bool) tea.Cmd
	}

	ModalChangeMsg struct{ Modal bool }
	QuitMsg        struct{}
	// LiveRoundUpdatedMsg signals that the live round (assistant/tools) changed.
	LiveRoundUpdatedMsg struct{}
	// HistoryPrintMsg carries rendered content to print via tea.Println/Printf.
	HistoryPrintMsg struct{ Content string }
)

func maybeAppend(s []tea.Cmd, c tea.Cmd) []tea.Cmd {
	if c != nil {
		s = append(s, c)
	}
	return s
}

func Dispatch(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
