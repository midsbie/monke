package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/types"
)

type (
	Hint struct {
		Key  string
		Keys []string
		Desc string
	}
)

// Messages used by the TUI runtime.
type (
	CancelTurnMsg       struct{}
	LiveRoundUpdatedMsg struct{}
	QuitMsg             struct{}

	SetHintBarMsg struct {
		Hints []Hint
	}

	SetUsageMsg struct {
		Tokens   types.TokenUsage
		Messages types.MessageCounters
	}

	// File picker
	CancelFilePickerMsg struct{}
	SubmitFilePickerMsg struct {
		Selection string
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
)

func Dispatch(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
