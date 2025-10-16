package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/transcript"
)

// Messages used by the TUI runtime.

type (
	ToolAuthRequestMsg struct {
		Name, Preview string
		OnAuth        func(allowed bool) tea.Cmd
	}

	ModalChangeMsg    struct{ Modal bool }
	QuitMsg           struct{}
	ReadModelDeltaMsg struct{ D transcript.Delta }
)

func maybeAppend(s []tea.Cmd, c tea.Cmd) []tea.Cmd {
	if c != nil {
		s = append(s, c)
	}
	return s
}

func Dispatch(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
