package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	styleHeader    = lipgloss.NewStyle().Bold(true)
	styleError     = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
	styleTool      = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	styleAssistant = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	styleSystem    = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	styleUser      = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	styleHelp      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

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

	// Status chip styles
	styleStatusChipBase = lipgloss.NewStyle().
				Padding(0, 1).
				Margin(0).
				Align(lipgloss.Left)

	// Status chip tone variants
	styleStatusOK     = styleStatusChipBase.Foreground(lipgloss.Color("22"))
	styleStatusStop   = styleStatusChipBase.Foreground(lipgloss.Color("231"))
	styleStatusCancel = styleStatusChipBase.Foreground(lipgloss.Color("252"))
	styleStatusInfo   = styleStatusChipBase.Foreground(lipgloss.Color("252"))

	// Status chip inner parts
	styleStatusIcon   = lipgloss.NewStyle().Bold(true).MarginRight(1)
	styleStatusPhrase = lipgloss.NewStyle()
)
