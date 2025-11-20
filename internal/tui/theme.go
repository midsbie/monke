package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	// Palette tuned for dark terminals (xterm-256)
	cBlack         = lipgloss.Color("16")  // Grey0
	cWhite         = lipgloss.Color("231") // Grey100
	cOK            = lipgloss.Color("35")  // SpringGreen3
	cOnOK          = cBlack
	cWarn          = lipgloss.Color("178") // Gold3
	cOnWarn        = cBlack
	cErr           = lipgloss.Color("160") // Red3
	cOnErr         = cWhite
	cInfo          = lipgloss.Color("244") // Grey50
	cOnInfo        = cWhite
	cText          = lipgloss.Color("250") // Grey74
	cUserPrompt    = lipgloss.Color("81")  // 152")
	cCommandPrompt = lipgloss.Color("141")
	cUser          = lipgloss.Color("252") // Grey82
	cAgent         = lipgloss.Color("152") // LightCyan3; alternatives: 188, Grey84; 195, LightCyan1
	cAccent        = lipgloss.Color("39")  // DeepSkyBlue1
	cOnAccent      = cWhite
	cMuted         = lipgloss.Color("240") // Grey35
	cOnMuted       = cText

	// Code block syntax highlighting palette (Emacs default dark theme)
	// Mapped from Emacs font-lock faces for (min-colors 88) (background dark)
	// Using xterm-256 color codes where possible, hex for non-standard X11 colors
	cCodeFg           = lipgloss.Color("248")     // Grey66; neutral foreground
	cCodeKeyword      = lipgloss.Color("51")      // Cyan1; font-lock-keyword-face
	cCodeString       = lipgloss.Color("#ffa07a") // LightSalmon (255,160,122); font-lock-string-face
	cCodeNumber       = cCodeString
	cCodeComment      = lipgloss.Color("#ff7f24") // chocolate1 (255,127,36); font-lock-comment-face
	cCodeFunction     = lipgloss.Color("#87cefa") // LightSkyBlue (135,206,250); font-lock-function-name-face
	cCodeType         = lipgloss.Color("#98fb98") // PaleGreen (152,251,152); font-lock-type-face
	cCodeConstant     = lipgloss.Color("#7fffd4") // Aquamarine (127,255,212); font-lock-constant-face
	cCodeOperator     = cCodeKeyword
	cCodePunctuation  = lipgloss.Color("246")     // no specific face, dimmed
	cCodeError        = cErr                      // Reuse error color
	cCodeNameBuiltin  = lipgloss.Color("#b0c4de") // LightSteelBlue (176,196,222); font-lock-builtin-face
	cCodeNameVariable = lipgloss.Color("#eedd82") // LightGoldenrod (238,221,130); font-lock-variable-name-face

	styleHeader = lipgloss.NewStyle().Bold(true)
	styleHelp   = lipgloss.NewStyle().Foreground(cInfo)
	styleWarn   = lipgloss.NewStyle().Foreground(cWarn)

	styleCommand        = lipgloss.NewStyle().Foreground(cText)
	styleCommandPreview = styleCommand.PaddingLeft(2)

	styleUserPrompt    = lipgloss.NewStyle().Foreground(cUserPrompt)
	styleCommandPrompt = lipgloss.NewStyle().Foreground(cCommandPrompt)

	styleMessage   = lipgloss.NewStyle().PaddingBottom(1)
	styleAssistant = lipgloss.NewStyle().Foreground(cAgent)
	styleSystem    = lipgloss.NewStyle().Foreground(cInfo)
	styleUser      = lipgloss.NewStyle().Foreground(cUser)
	styleError     = lipgloss.NewStyle().Foreground(cErr)

	// List bullets for tool runs
	styleBullet = lipgloss.NewStyle().PaddingRight(1)

	// Tool line atoms
	styleToolSection        = lipgloss.NewStyle().Padding(0, 0, 0, 2)
	styleToolSectionBegin   = styleToolSection.PaddingTop(1)
	styleToolSectionEnd     = lipgloss.NewStyle().PaddingTop(1)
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

var (
	promptUser    = lipgloss.ThickBorder().Left + " "
	promptCommand = "> "
)
