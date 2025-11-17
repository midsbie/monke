package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	// Palette tuned for dark terminals (xterm-256)
	cBlack    = lipgloss.Color("16")  // Grey0
	cWhite    = lipgloss.Color("231") // Grey100
	cOK       = lipgloss.Color("35")  // SpringGreen3
	cOnOK     = cBlack
	cWarn     = lipgloss.Color("178") // Gold3
	cOnWarn   = cBlack
	cErr      = lipgloss.Color("160") // Red3
	cOnErr    = cWhite
	cInfo     = lipgloss.Color("244") // Grey50
	cOnInfo   = cWhite
	cText     = lipgloss.Color("250") // Grey74
	cUser     = lipgloss.Color("44")  // DarkTurquoise
	cAgent    = lipgloss.Color("152") // LightCyan3; alternatives: 188, Grey84; 195, LightCyan1
	cAccent   = lipgloss.Color("39")  // DeepSkyBlue1
	cOnAccent = cWhite
	cMuted    = lipgloss.Color("240") // Grey35
	cOnMuted  = cText

	// Code block syntax highlighting palette
	cCodeFg           = lipgloss.Color("248") // Grey66; neutral foreground
	cCodeKeyword      = lipgloss.Color("141") // LightPurple
	cCodeString       = lipgloss.Color("143") // DarkKhaki
	cCodeNumber       = lipgloss.Color("173") // LightSalmon3
	cCodeComment      = lipgloss.Color("102") // Grey53
	cCodeFunction     = lipgloss.Color("111") // LightSkyBlue3; function names
	cCodeType         = lipgloss.Color("179") // LightGoldenrod3
	cCodeConstant     = lipgloss.Color("216") // LightSalmon1
	cCodeOperator     = lipgloss.Color("180") // Tan
	cCodePunctuation  = lipgloss.Color("246") // Grey58
	cCodeError        = cErr                  // Reuse error color
	cCodeNameBuiltin  = lipgloss.Color("117") // SkyBlue1
	cCodeNameVariable = lipgloss.Color("252") // Grey82

	styleHeader = lipgloss.NewStyle().Bold(true)
	styleHelp   = lipgloss.NewStyle().Foreground(cInfo)
	styleWarn   = lipgloss.NewStyle().Foreground(cWarn)

	styleCommand        = lipgloss.NewStyle().Foreground(cText)
	styleCommandPreview = styleCommand.PaddingLeft(2)

	styleMessage   = lipgloss.NewStyle().PaddingBottom(1)
	styleAssistant = styleMessage.Foreground(cAgent)
	styleSystem    = styleMessage.Foreground(cInfo)
	styleUser      = styleMessage.Foreground(cUser)
	styleError     = styleMessage.Foreground(cErr)

	// List bullets for tool runs
	styleBullet = lipgloss.NewStyle().PaddingRight(1)

	// Tool line atoms
	styleToolSection        = lipgloss.NewStyle().Padding(0, 0, 0, 2)
	styleToolSectionBegin   = styleToolSection.PaddingTop(1)
	styleToolSectionEnd     = styleToolSection.PaddingTop(1)
	styleToolName           = lipgloss.NewStyle().Bold(true)
	styleToolSummary        = lipgloss.NewStyle().Foreground(cInfo)
	styleToolDuration       = lipgloss.NewStyle().Foreground(cMuted)
	styleToolPermissionText = lipgloss.NewStyle().Foreground(cAccent).Padding(1, 0, 0, 2)
	styleToolOutput         = lipgloss.NewStyle().Foreground(cMuted).Padding(1, 0, 0, 4)

	styleToolDone     = lipgloss.NewStyle().Foreground(cOK)
	styleToolCanceled = lipgloss.NewStyle().Foreground(cErr)
	styleToolRunning  = lipgloss.NewStyle().Foreground(cAccent)
	styleToolPending  = lipgloss.NewStyle().Foreground(cMuted)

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
	styleOptionActive = styleOption.Bold(true).Background(cInfo).Foreground(cOnInfo)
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
