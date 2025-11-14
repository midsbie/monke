package tui

import (
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

type Spinner struct {
	keymap KeyMap
	sp     spinner.Model
}

func NewSpinner() *Spinner {
	m := &Spinner{keymap: DefaultKeyMap()}
	m.sp.Spinner = spinner.Dot
	return m
}

func (m *Spinner) Init() tea.Cmd {
	return tea.Batch(m.setHintBar, m.sp.Tick)
}

func (m *Spinner) Update(msg tea.Msg) (_ *Spinner, cmd tea.Cmd) {
	switch t := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(t, m.keymap.Cancel):
			return m, Dispatch(CancelTurnMsg{})
		}
	}

	m.sp, cmd = m.sp.Update(msg)
	return m, cmd
}

func (m *Spinner) View() string {
	return m.sp.View() + " Thinking"
}

func (m *Spinner) Tick() tea.Msg {
	return m.sp.Tick()
}

func (m *Spinner) setHintBar() tea.Msg {
	hints := []Hint{
		{Key: m.keymap.Cancel.Help().Key, Desc: "cancel"},
		{Key: m.keymap.Quit.Help().Key, Desc: "quit"},
	}
	return SetHintBarMsg{Hints: hints}
}
