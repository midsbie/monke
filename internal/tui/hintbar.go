package tui

import (
	"log/slog"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type Hint struct {
	Key  string
	Keys []string
	Desc string
}

type SetHintBarMsg struct {
	Hints []Hint
}

type HintBar struct {
	bar string
}

func NewHintBar() *HintBar {
	return &HintBar{}
}

func (hb *HintBar) Init() tea.Cmd {
	return nil
}

func (hb *HintBar) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case SetHintBarMsg:
		hb.render(t.Hints)
		return hb, nil
	}

	return hb, nil
}

func (hb *HintBar) render(hints []Hint) {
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
	hb.bar = func() string {
		if r == "" {
			return ""
		}
		return styleHelp.Render("  " + r)
	}()

	slog.Debug("HintBar updated", "hints", hints, "rendered", hb.bar)
}

func (hb *HintBar) View() string {
	return hb.bar
}
