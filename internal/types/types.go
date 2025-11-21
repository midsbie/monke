package types

import (
	"log/slog"
	"strings"
)

// TokenUsage represents model token consumption.
type TokenUsage struct {
	Input  int `json:"input"`
	Cached int `json:"cached"`
	Output int `json:"output"`
}

func (u *TokenUsage) Add(n *TokenUsage) {
	u.Input += n.Input
	u.Cached += n.Cached
	u.Output += n.Output
}

// IsZero reports whether all token usage fields are zero.
func (u TokenUsage) IsZero() bool {
	return u.Input == 0 && u.Cached == 0 && u.Output == 0
}

// LogValue implements slog.LogValuer for structured logging.
func (u TokenUsage) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Int("input", u.Input),
		slog.Int("cached", u.Cached),
		slog.Int("output", u.Output),
	)
}

type MessageCounters struct {
	User, Assistant, Tools int
}

// LogValue implements slog.LogValuer for structured logging.
func (m MessageCounters) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Int("user", m.User),
		slog.Int("assistant", m.Assistant),
		slog.Int("tools", m.Tools),
	)
}

// ToolDisplayMode controls how tool output should be rendered in the UI.
// It is advisory metadata carried alongside tool results; the transcript
// records full content regardless of display mode.
type ToolDisplayMode int

const (
	// ToolDisplayFull renders the full tool output (subject to global safety caps).
	ToolDisplayFull ToolDisplayMode = iota
	// ToolDisplaySummaryOnly renders tool header and summary only, without output.
	ToolDisplaySummaryOnly
	// ToolDisplaySummaryWithSnippet renders header/summary plus a small snippet.
	ToolDisplaySummaryWithSnippet
)

// String returns a human-readable representation of the display mode.
func (m ToolDisplayMode) String() string {
	switch m {
	case ToolDisplayFull:
		return "Full"
	case ToolDisplaySummaryOnly:
		return "SummaryOnly"
	case ToolDisplaySummaryWithSnippet:
		return "SummaryWithSnippet"
	default:
		return "Unknown"
	}
}

// ToolDisplayModeFromString parses a string label into a ToolDisplayMode.
// Unknown values default to ToolDisplayFull.
func ToolDisplayModeFromString(s string) ToolDisplayMode {
	v := strings.TrimSpace(s)
	switch {
	case strings.EqualFold(v, ToolDisplayFull.String()):
		return ToolDisplayFull
	case strings.EqualFold(v, ToolDisplaySummaryOnly.String()):
		return ToolDisplaySummaryOnly
	case strings.EqualFold(v, ToolDisplaySummaryWithSnippet.String()):
		return ToolDisplaySummaryWithSnippet
	default:
		return ToolDisplayFull
	}
}

// LogValue implements slog.LogValuer for structured logging.
func (m ToolDisplayMode) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Int("mode", int(m)),
		slog.String("label", m.String()),
	)
}

// ContentFormat describes the rendering format of textual content.
// It allows tools and renderers to coordinate on how to present content
// such as plain text vs markdown.
type ContentFormat string

const (
	ContentFormatPlain    ContentFormat = "plain"
	ContentFormatMarkdown ContentFormat = "markdown"
)
