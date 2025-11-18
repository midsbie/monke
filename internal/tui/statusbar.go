package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type (
	// StatusComponent is a sum type for status bar message components.
	StatusComponent interface{ isStatusComponent() }

	StatusText struct{ Text string }
	StatusKey  struct{ Key string }
)

func (StatusText) isStatusComponent() {}
func (StatusKey) isStatusComponent()  {}

// Helper constructors for status bar components.
func Text(s string) StatusComponent { return StatusText{s} }
func Key(k string) StatusComponent  { return StatusKey{k} }

// QuickStatus is a convenience helper for simple status messages without formatting.
func QuickStatus(text string) []StatusComponent {
	return []StatusComponent{Text(text)}
}

type SetStatusBarMsg struct{ Components []StatusComponent }
type PushStatusBarMsg struct{ Components []StatusComponent }
type PopStatusBarMsg struct{}

type StatusBar struct {
	statuses []string
}

func NewStatusBar() *StatusBar {
	return &StatusBar{
		statuses: []string{},
	}
}

func (sb *StatusBar) Init() tea.Cmd {
	return nil
}

func (sb *StatusBar) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case SetStatusBarMsg:
		sb.replace(sb.render(t.Components))
		return sb, nil

	case PushStatusBarMsg:
		sb.push(sb.render(t.Components))

	case PopStatusBarMsg:
		sb.pop()
	}

	return sb, nil
}

func (sb *StatusBar) render(components []StatusComponent) string {
	var parts []string
	for _, c := range components {
		switch t := c.(type) {
		case StatusText:
			parts = append(parts, t.Text)
		case StatusKey:
			parts = append(parts, keyToken(prettyKey(t.Key)))
		}
	}
	return strings.Join(parts, "")
}

func (sb *StatusBar) push(text string) {
	sb.statuses = append(sb.statuses, text)
}

func (sb *StatusBar) replace(text string) {
	if len(sb.statuses) < 1 {
		sb.push(text)
		return
	}

	sb.statuses[len(sb.statuses)-1] = text
}

func (sb *StatusBar) pop() {
	if len(sb.statuses) > 0 {
		sb.statuses = sb.statuses[:len(sb.statuses)-1]
	}
}

func (sb *StatusBar) View() string {
	if len(sb.statuses) < 1 {
		return ""
	}

	return sb.statuses[len(sb.statuses)-1]
}
