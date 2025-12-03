package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	promptUser    = lipgloss.ThickBorder().Left
	promptCommand = lipgloss.NewStyle().Foreground(cCommandPrompt).Render("> ")
)

var (
	// ==========================================================================
	// Palette: "Tango Modern"
	// Inspired by the GNOME Tango palette, adapted for 256-color terminals.
	// Warm, balanced, easy on the eyes for long coding sessions.
	// ==========================================================================

	// Base tones (Tango Aluminium)
	cBlack = lipgloss.Color("235") // Softer than true black; #262626
	cWhite = lipgloss.Color("253") // Warm white, not harsh; #dadada

	// Semantic: Success (Tango Chameleon)
	cSuccess     = lipgloss.Color("35")  // Green3; calm, reassuring green
	cFgOnSuccess = lipgloss.Color("232") // Darkest black

	// Semantic: Warning (Tango Butter/Orange)
	cWarn     = lipgloss.Color("214") // Orange1; visible but not glaring
	cFgOnWarn = cBlack

	// Semantic: Error (Tango Scarlet)
	cErr     = lipgloss.Color("160") // Red3; strong, attention-grabbing red
	cFgOnErr = cWhite

	// Semantic: Info (Tango Aluminium mid)
	cInfo     = lipgloss.Color("245") // Grey54; neutral info tone
	cFgOnInfo = lipgloss.Color("235") // Grey15

	// Text hierarchy
	cText = lipgloss.Color("252") // Grey82; primary readable text

	// Prompt/Input styling
	cUserPrompt    = lipgloss.Color("109") // LightSkyBlue3; muted teal-blue
	cCommandPrompt = lipgloss.Color("139") // Grey63 with purple tint
	cUser          = lipgloss.Color("254") // Near-white for user input

	// Agent/Assistant
	cAgent = lipgloss.Color("250") // Slightly muted than user text

	// Accent (Tango Sky Blue, brighter)
	cAccent     = lipgloss.Color("74") // SkyBlue3; draws attention
	cFgOnAccent = cWhite

	// Muted/Secondary (Tango Aluminium dark)
	cMuted     = lipgloss.Color("241") // Grey39; secondary information
	cFgOnMuted = lipgloss.Color("250")

	// ==========================================================================
	// Code block syntax highlighting
	// ==========================================================================
	cCodeFg           = lipgloss.Color("252") // Base text
	cCodeKeyword      = lipgloss.Color("74")  // SkyBlue3; Tango Sky Blue
	cCodeString       = lipgloss.Color("222") // LightGoldenrod2; Tango Butter
	cCodeNumber       = lipgloss.Color("216") // LightSalmon1; Tango Orange light
	cCodeComment      = lipgloss.Color("244") // slightly darker than cCodeFg; de-emphasized
	cCodeFunction     = lipgloss.Color("114") // PaleGreen3; Tango Green
	cCodeType         = lipgloss.Color("176") // Plum3; Tango Plum
	cCodeConstant     = lipgloss.Color("215") // SandyBrown; Tango Orange
	cCodeOperator     = cCodeKeyword
	cCodePunctuation  = lipgloss.Color("245") // Dimmed, unobtrusive
	cCodeError        = cErr
	cCodeNameBuiltin  = lipgloss.Color("109") // LightSkyBlue3; subtle distinction
	cCodeNameVariable = lipgloss.Color("186") // LightGoldenrod2
)

var (
	// ==========================================================================
	// Styles
	// ==========================================================================
	styleHeader = lipgloss.NewStyle().Bold(true)
	styleHelp   = lipgloss.NewStyle().Foreground(cInfo)
	styleWarn   = lipgloss.NewStyle().Foreground(cWarn)

	styleMessage   = lipgloss.NewStyle().MarginBottom(1)
	styleAssistant = styleMessage.Foreground(cAgent)
	styleSystem    = styleMessage.Foreground(cInfo)
	styleCommand   = lipgloss.NewStyle().Foreground(cText)
	styleUser      = styleMessage.
			Foreground(cUser).
			BorderStyle(lipgloss.Border{Left: promptUser}).
			BorderLeft(true).
			BorderForeground(cUserPrompt).
			PaddingLeft(1)
	styleError = lipgloss.NewStyle().Foreground(cErr)

	// Authorization prompt
	styleCommandPreview = styleCommand.PaddingLeft(2)

	// List bullets for tool runs
	styleBullet = lipgloss.NewStyle().PaddingRight(1)

	// Tool line atoms
	styleToolBlock       = styleMessage.PaddingLeft(2)
	styleToolName        = lipgloss.NewStyle().Foreground(cText).Bold(true)
	styleToolDuration    = lipgloss.NewStyle().Foreground(cMuted)
	styleToolPreviewText = lipgloss.NewStyle().Foreground(cAccent).Padding(1, 0, 0, 2)
	styleToolSummary     = lipgloss.NewStyle().Foreground(cInfo)
	styleToolOutput      = lipgloss.NewStyle().Foreground(cMuted).Padding(1, 0, 0, 4)

	styleToolDone     = lipgloss.NewStyle().Foreground(cSuccess)
	styleToolCanceled = lipgloss.NewStyle().Foreground(cErr)
	styleToolRunning  = lipgloss.NewStyle().Foreground(cAccent)
	styleToolPending  = lipgloss.NewStyle().Foreground(cMuted)

	// Turn duration styles
	styleTurnDurationActive  = lipgloss.NewStyle().Foreground(cSuccess)
	styleTurnDurationStopped = lipgloss.NewStyle().Foreground(cMuted)
	styleTurnStatusDuration  = styleToolDuration

	// Badges
	styleBadge       = lipgloss.NewStyle().Padding(0, 1).Bold(true)
	styleBadgeOK     = styleBadge.Background(cSuccess).Foreground(cFgOnSuccess)
	styleBadgeWarn   = styleBadge.Background(cWarn).Foreground(cFgOnWarn)
	styleBadgeDanger = styleBadge.Background(cErr).Foreground(cFgOnErr)

	// Status chip tone
	styleStatusBadge  = lipgloss.NewStyle()
	styleStatusPhrase = lipgloss.NewStyle().MarginLeft(2)

	// Options
	styleOption       = lipgloss.NewStyle().Padding(0, 1).MarginRight(1)
	styleOptionActive = styleOption.Bold(true).Background(cInfo).Foreground(cFgOnInfo)
	styleOptionStatus = lipgloss.NewStyle().Foreground(cInfo)

	// Key token style
	styleKey       = lipgloss.NewStyle().Foreground(cInfo).Bold(true)
	styleHint      = lipgloss.NewStyle().Foreground(cInfo)
	styleSectionHd = lipgloss.NewStyle().Bold(true)
)
