package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	// Palette tuned for dark terminals (xterm-256)
	cBlack          = lipgloss.Color("16")
	cWhite          = lipgloss.Color("231")
	cOK             = lipgloss.Color("35") // green-cyan
	cOnOK           = cBlack
	cWarn           = lipgloss.Color("178") // amber
	cOnWarn         = cBlack
	cErr            = lipgloss.Color("160") // red
	cOnErr          = cWhite
	cInfo           = lipgloss.Color("244") // dim gray
	cText           = lipgloss.Color("250") // light gray
	cAgent          = lipgloss.Color("44")  // deep cyan
	cAccent         = lipgloss.Color("39")  // neutral-active, typically blue
	cOnAccent       = cWhite
	cNeutralMuted   = lipgloss.Color("240") // low-salience neutral
	cOnNeutralMuted = cText

	styleHeader = lipgloss.NewStyle().Bold(true)
	styleHelp   = lipgloss.NewStyle().Foreground(cInfo)
	styleWarn   = lipgloss.NewStyle().Foreground(cWarn)

	styleCommand        = lipgloss.NewStyle().Foreground(cText)
	styleCommandPreview = styleCommand.PaddingLeft(2)

	styleMessage   = lipgloss.NewStyle().PaddingBottom(1)
	styleAssistant = styleMessage.Foreground(cAgent)
	styleSystem    = styleMessage.Foreground(cInfo)
	styleUser      = styleMessage.Foreground(cText)
	styleError     = styleMessage.Foreground(cErr)

	// List bullets for tool runs
	styleBullet = lipgloss.NewStyle().PaddingRight(1)

	// Tool line atoms
	styleToolName     = lipgloss.NewStyle().Bold(true)
	styleToolSummary  = lipgloss.NewStyle().Foreground(cInfo)
	styleToolDuration = lipgloss.NewStyle().Foreground(cNeutralMuted)
	styleToolOutput   = lipgloss.NewStyle().Foreground(cNeutralMuted).
				Margin(0, 0, 0, 3) // indent under bullet

	styleToolDone     = lipgloss.NewStyle().Foreground(cOK)
	styleToolCanceled = lipgloss.NewStyle().Foreground(cErr)
	styleToolRunning  = lipgloss.NewStyle().Foreground(cAccent)
	styleToolPending  = lipgloss.NewStyle().Foreground(cNeutralMuted)

	// Badges
	styleBadge       = lipgloss.NewStyle().Padding(0, 1).Bold(true)
	styleBadgeOK     = styleBadge.Background(cOK).Foreground(cOnOK)
	styleBadgeWarn   = styleBadge.Background(cWarn).Foreground(cOnWarn)
	styleBadgeDanger = styleBadge.Background(cErr).Foreground(cOnErr)

	// Status chip tone
	styleStatusBadge  = lipgloss.NewStyle()
	styleStatusPhrase = lipgloss.NewStyle().MarginLeft(2)

	// Options
	styleOption       = lipgloss.NewStyle().Padding(0, 1).MarginRight(1)
	styleOptionActive = styleOption.Bold(true).Background(lipgloss.Color("236")).Foreground(lipgloss.Color("229"))
	styleOptionStatus = lipgloss.NewStyle().Foreground(cInfo)

	// Modal
	styleModalFrame = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder(), true).
			BorderForeground(lipgloss.Color("6")).
			Padding(0, 1)
	styleModalTitle = lipgloss.NewStyle().Bold(true)

	// Key token style
	styleKey       = lipgloss.NewStyle().Foreground(cInfo).Bold(true)
	styleHint      = lipgloss.NewStyle().Foreground(cInfo)
	styleSectionHd = lipgloss.NewStyle().Bold(true)
)
