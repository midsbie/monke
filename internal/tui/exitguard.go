package tui

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

type disarmQuitMsg struct{}

type ExitGuard struct {
	guard ConfirmGuard
}

func NewExitGuard() *ExitGuard {
	return &ExitGuard{
		guard: NewConfirmGuard(quitConfirmDuration, disarmQuitMsg{}),
	}
}

func (eg *ExitGuard) Init() tea.Cmd { return nil }

func (eg *ExitGuard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, globalKeyMap.Quit):
			if eg.guard.Armed() {
				return eg, Dispatch(QuitMsg{})
			}

			return eg, tea.Batch(
				Dispatch(PushStatusBarMsg{
					Components: []StatusComponent{
						Text("Hit "), Key("C-c"), Text(" again to quit"),
					},
				}),
				eg.guard.Arm(),
			)
		}

	case disarmQuitMsg:
		eg.guard.Disarm()
		return eg, Dispatch(PopStatusBarMsg{})
	}

	return eg, nil
}

func (eg *ExitGuard) View() string { return "" }
