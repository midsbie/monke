package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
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

	// Turn duration tracking
	TickDurationMsg    struct{}
	SetTurnDurationMsg struct {
		Duration time.Duration
		Active   bool
	}

	// Authorization
	RequestToolAuthMsg struct {
		Name, PermissionText string
		OnAuth               func(allowed bool, remember bool) tea.Cmd
	}
	EndToolAuthRequestMsg struct{}

	WorkspaceChangedMsg struct {
		Workspace *workspace.Workspace
	}
)

func Dispatch(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
