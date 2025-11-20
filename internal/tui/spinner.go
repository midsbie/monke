package tui

import (
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

type Spinner struct {
	sp spinner.Model
}

func NewSpinner() *Spinner {
	m := &Spinner{}
	// m.sp.Spinner = spinner.Spinner{
	// 	Frames: []string{"🙈", "🙉", "🙊", "🙉"},
	// 	FPS:    time.Second / 3,
	// }
	//
	// Custom spinner above suffers from poor visibility in terminals with dark background;
	// using stock Dot spinner.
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
		case key.Matches(t, globalKeyMap.Cancel):
			return s, Dispatch(CancelTurnMsg{})
		}
	}

	s.sp, cmd = s.sp.Update(msg)
	return s, cmd
}

func (s *Spinner) View() string {
	return s.sp.View() + " Working"
}

func (s *Spinner) Tick() tea.Msg {
	return s.sp.Tick()
}

func (s *Spinner) setHintBar() tea.Msg {
	hints := []Hint{
		{Key: globalKeyMap.Cancel.Help().Key, Desc: "cancel"},
		{Key: globalKeyMap.Quit.Help().Key, Desc: "quit"},
	}
	return SetHintBarMsg{Hints: hints}
}
