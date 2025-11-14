package tui

import (
	"log/slog"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type HintBar struct {
	bar string
}

func NewHintBar() *HintBar {
	return &HintBar{}
}

func (m *HintBar) Init() tea.Cmd {
	return nil
}

func (m *HintBar) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case SetHintBarMsg:
		m.render(t.Hints)
		return m, nil
	}

	return m, nil
}

func (m *HintBar) render(hints []Hint) {
	items := []string{}
	for _, h := range hints {
		r := func() string {
			if len(h.Keys) > 0 {
				return helpCombo(h.Keys, h.Desc)
			}
			return helpItem(h.Key, h.Desc)
		}()
		if r != "" {
			items = append(items, r)
		}
	}

	r := strings.Join(items, "   ")
	m.bar = func() string {
		if r == "" {
			return ""
		}
		return styleHelp.Render("  " + r)
	}()

	slog.Debug("HintBar updated", "hints", hints, "rendered", m.bar)
}

func (m *HintBar) View() string {
	return m.bar
}
