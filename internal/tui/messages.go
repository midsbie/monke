package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/types"
)

type (
	LiveRoundUpdatedMsg struct{}
	QuitMsg             struct{}

	SetUsageMsg struct {
		Tokens   types.TokenUsage
		Messages types.MessageCounters
	}

	// Turn
	BeginTurnMsg  struct{}
	CancelTurnMsg struct{}
	EndTurnMsg    struct{}

	// Authorization
	RequestToolAuthMsg struct {
		Name, PermissionText string
		OnAuth               func(allowed bool, remember bool) tea.Cmd
	}
	EndToolAuthRequestMsg struct{}
)

func Dispatch(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
