package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	styleHeader = lipgloss.NewStyle().Bold(true)
	styleError  = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
	styleTool   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	styleHelp   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	// Key token style
	styleKey  = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Bold(true)
	styleHint = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
)
