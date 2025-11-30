package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type ConfirmGuard struct {
	armed    bool
	duration time.Duration
	disarm   tea.Msg // which msg to emit when timeout hits
}

func NewConfirmGuard(duration time.Duration, disarm tea.Msg) ConfirmGuard {
	return ConfirmGuard{
		duration: duration,
		disarm:   disarm,
	}
}

func (g *ConfirmGuard) Armed() bool {
	return g.armed
}

// Arm sets the guard and returns the Tick command to schedule disarm.
func (g *ConfirmGuard) Arm() tea.Cmd {
	g.armed = true
	return tea.Tick(g.duration, func(time.Time) tea.Msg {
		return g.disarm
	})
}

func (g *ConfirmGuard) Disarm() {
	g.armed = false
}
