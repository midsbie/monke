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

type PushHintBarMsg struct {
	Hints []Hint
}

type SetHintBarMsg struct {
	Hints []Hint
}

type PopHintBarMsg struct{}

type HintBar struct {
	bars []string
}

func NewHintBar() *HintBar {
	return &HintBar{
		bars: []string{},
	}
}

func (hb *HintBar) Init() tea.Cmd {
	return nil
}

func (hb *HintBar) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case SetHintBarMsg:
		hb.replace(hb.render(t.Hints))
		return hb, nil

	case PushHintBarMsg:
		hb.push(hb.render(t.Hints))

	case PopHintBarMsg:
		hb.pop()
	}

	return hb, nil
}

func (hb *HintBar) render(hints []Hint) string {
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
	rendered := func() string {
		if r == "" {
			return ""
		}
		return styleHelp.Render("  " + r)
	}()

	slog.Debug("HintBar rendered", "hints", hints, "rendered", rendered)
	return rendered
}

func (hb *HintBar) push(bar string) {
	hb.bars = append(hb.bars, bar)
}

func (hb *HintBar) replace(bar string) {
	if len(hb.bars) < 1 {
		hb.push(bar)
		return
	}

	hb.bars[len(hb.bars)-1] = bar
}

func (hb *HintBar) pop() {
	if len(hb.bars) > 0 {
		hb.bars = hb.bars[:len(hb.bars)-1]
	}
}

func (hb *HintBar) View() string {
	if len(hb.bars) < 1 {
		return ""
	}

	return hb.bars[len(hb.bars)-1]
}
