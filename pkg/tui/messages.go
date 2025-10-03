package tui

import tea "github.com/charmbracelet/bubbletea"

// Agent and system event messages that flow into the TUI.

type AgentTextChunkMsg struct{ Text string }
type AgentTextDoneMsg struct{}
type UsageMsg struct{ In, Out, Cached int }
type ToolStartMsg struct{ Name, Preview string }
type ToolEndMsg struct {
	Name, Summary string
	Ms            int64
	Metrics       map[string]int
}
type ToolAuthRequestMsg struct{ Name, Preview string }
type ToolAuthResultMsg struct{ Allowed bool }
type ErrorMsg struct{ Err error }
type StatusMsg struct {
	Header string
	Footer string
}
type QuitMsg struct{}

// UI control messages
type SpinnerStartMsg struct{}
type SpinnerStopMsg struct{}

// Cmd helpers
func CmdSend(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
