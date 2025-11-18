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

func (s *Spinner) Init() tea.Cmd {
	return tea.Batch(s.setHintBar, s.sp.Tick)
}

func (s *Spinner) Update(msg tea.Msg) (_ *Spinner, cmd tea.Cmd) {
	switch t := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(t, s.keymap.Cancel):
			return s, Dispatch(CancelTurnMsg{})
		}
	}

	s.sp, cmd = s.sp.Update(msg)
	return s, cmd
}

func (s *Spinner) View() string {
	return s.sp.View() + " Thinking"
}

func (s *Spinner) Tick() tea.Msg {
	return s.sp.Tick()
}

func (s *Spinner) setHintBar() tea.Msg {
	hints := []Hint{
		{Key: s.keymap.Cancel.Help().Key, Desc: "cancel"},
		{Key: s.keymap.Quit.Help().Key, Desc: "quit"},
	}
	return SetHintBarMsg{Hints: hints}
}
