package tui

import tea "github.com/charmbracelet/bubbletea"

// Agent and system event messages that flow into the TUI.

type (
	AgentTextChunkMsg struct {
		Text string
	}

	AgentTextDoneMsg struct{}

	UsageMsg struct {
		In, Out, Cached int
	}

	ToolStartMsg struct {
		Name, Preview string
	}

	ToolEndMsg struct {
		Name, Summary string
		Ms            int64
		Metrics       map[string]int
	}

	ToolAuthRequestMsg struct {
		Name, Preview string
	}

	ToolAuthResultMsg struct {
		Allowed bool
	}

	ErrorMsg struct {
		Err error
	}

	StatusMsg struct {
		Header string
		Footer string
	}

	QuitMsg struct{}

	// UI control messages
	SpinnerStartMsg struct{}

	SpinnerStopMsg struct{}
)

// Cmd helpers
func CmdSend(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
