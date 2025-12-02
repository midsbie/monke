package types

import (
	"log/slog"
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
