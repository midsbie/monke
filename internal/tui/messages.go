package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// Messages used by the TUI runtime.

type (
	QuitMsg struct{}
	// LiveRoundUpdatedMsg signals that the live round (assistant/tools) changed.
	LiveRoundUpdatedMsg struct{}

	Hint struct {
		Key  string
		Keys []string
		Desc string
	}
	SetHintBarMsg struct {
		Hints []Hint
	}

	// Turn
	BeginTurnMsg struct{}
	EndTurnMsg   struct{}

	// Authorization
	RequestToolAuthMsg struct {
		Name, PermissionText string
		OnAuth               func(allowed bool, remember bool) tea.Cmd
	}
	EndToolAuthRequestMsg struct{}

	// File picker
	SubmitFilePickerMsg struct {
		Selection string
	}
)

func maybeAppend(s []tea.Cmd, c tea.Cmd) []tea.Cmd {
	if c != nil {
		s = append(s, c)
	}
	return s
}

func Dispatch(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
