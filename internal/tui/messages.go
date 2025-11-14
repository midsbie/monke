package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/types"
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

	SubmitFilePickerMsg struct {
		Selection string
	}

	SetUsageMsg struct {
		Tokens   types.TokenUsage
		Messages types.MessageCounters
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
