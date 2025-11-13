package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// Messages used by the TUI runtime.

type (
	BeginTurnMsg struct{}
	EndTurnMsg   struct{}

	RequestToolAuthMsg struct {
		Name, PermissionText string
		OnAuth               func(allowed bool, remember bool) tea.Cmd
	}
	EndToolAuthRequestMsg struct{}

	QuitMsg struct{}
	// LiveRoundUpdatedMsg signals that the live round (assistant/tools) changed.
	LiveRoundUpdatedMsg struct{}

	ActivateFilePickerMsg struct {
		Query string
	}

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
