package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	styleHeader = lipgloss.NewStyle().Bold(true)
	styleError  = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
	styleTool   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	styleHelp   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	// Modal
	styleSectionHd      = lipgloss.NewStyle().Bold(true)
	styleCommand        = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	styleCommandPreview = styleCommand.PaddingLeft(2)

	styleBadge       = lipgloss.NewStyle().Padding(0, 1).Bold(true)
	styleBadgeOK     = styleBadge.Background(lipgloss.Color("22")).Foreground(lipgloss.Color("231"))
	styleBadgeWarn   = styleBadge.Background(lipgloss.Color("178")).Foreground(lipgloss.Color("233"))
	styleBadgeDanger = styleBadge.Background(lipgloss.Color("160")).Foreground(lipgloss.Color("231"))

	styleModalFrame = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder(), true).
			BorderForeground(lipgloss.Color("6")).
			Padding(0, 1)
	styleModalTitle = lipgloss.NewStyle().Bold(true)

	styleOption       = lipgloss.NewStyle().Padding(0, 1).MarginRight(1)
	styleOptionActive = styleOption.Bold(true).Background(lipgloss.Color("236")).Foreground(lipgloss.Color("229"))
	styleOptionStatus = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))

	// Key token style
	styleKey  = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Bold(true)
	styleHint = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
)
