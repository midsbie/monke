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
		CorrID, Name, Preview string
	}

	ToolEndMsg struct {
		CorrID        string
		Name, Summary string
		Ms            int64
		Metrics       map[string]int
	}

	ToolAuthRequestMsg struct {
		Name, Preview string
		OnAuth        func(allowed bool) tea.Cmd
	}

	ToolAuthResultMsg struct {
		Allowed bool
	}

	ErrorMsg struct {
		Err string
	}

	StatusMsg struct {
		Header string
		Status string
		Footer string
	}

	SystemMsg struct {
		Text string
	}

	ModalChangeMsg struct {
		Modal bool
	}

	SpinnerStartMsg struct{}
	SpinnerStopMsg  struct{}
	QuitMsg         struct{}
)

func maybeAppend(s []tea.Cmd, c tea.Cmd) []tea.Cmd {
	if c != nil {
		s = append(s, c)
	}
	return s
}

func Dispatch(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}
