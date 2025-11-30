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

type StatusID string

type overlayStatus struct {
	ID   StatusID
	Text string
}

type SetStatusBarMsg struct{ Components []StatusComponent }
type PushStatusBarMsg struct{ Components []StatusComponent }
type PopStatusBarMsg struct{}

type SetOverlayStatusMsg struct {
	ID         StatusID
	Components []StatusComponent
}

type ClearOverlayStatusMsg struct {
	ID StatusID
}

type StatusBar struct {
	statuses []string
	overlay  *overlayStatus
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
	case PushStatusBarMsg:
		sb.push(sb.render(t.Components))
	case PopStatusBarMsg:
		sb.pop()
	case SetOverlayStatusMsg:
		sb.setOverlay(sb.render(t.Components), t.ID)
	case ClearOverlayStatusMsg:
		sb.clearOverlay(t.ID)
	}

	return sb, nil
}

func (sb *StatusBar) setOverlay(text string, id StatusID) {
	if id == "" {
		// Overlay without ID should never be used; you can panic or just ignore.
		return
	}
	sb.overlay = &overlayStatus{
		ID:   id,
		Text: text,
	}
}

func (sb *StatusBar) clearOverlay(id StatusID) {
	if sb.overlay == nil {
		return
	}
	if id == "" {
		// Never allow anonymous clears; overlays are owned.
		return
	}
	if sb.overlay.ID == id {
		sb.overlay = nil
	}
	// If IDs don't match, silent no-op.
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
	if sb.overlay != nil {
		return sb.overlay.Text
	}

	if len(sb.statuses) < 1 {
		return ""
	}

	return sb.statuses[len(sb.statuses)-1]
}
