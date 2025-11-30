package tui

import (
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

const quitConfirmDuration = time.Second

type disarmQuitMsg struct{}

type ExitGuard struct {
	armed bool
}

func NewExitGuard() *ExitGuard {
	return &ExitGuard{}
}

func (eg *ExitGuard) Init() tea.Cmd {
	return nil
}

func (eg *ExitGuard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, globalKeyMap.Quit):
			if eg.armed {
				return eg, Dispatch(QuitMsg{})
			}

			eg.armed = true
			return eg, tea.Batch(
				Dispatch(PushStatusBarMsg{
					Components: []StatusComponent{Text("Hit "), Key("C-c"), Text(" again to quit")},
				}),
				tea.Tick(quitConfirmDuration, func(t time.Time) tea.Msg {
					return disarmQuitMsg{}
				}))
		}

	case disarmQuitMsg:
		eg.armed = false
		return eg, Dispatch(PopStatusBarMsg{})
	}

	return eg, nil
}

func (eg *ExitGuard) View() string {
	return ""
}
