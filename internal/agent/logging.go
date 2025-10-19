package agent

import (
	"context"
	"log/slog"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/utf8util"
)

// dumpMessages logs a debug dump of messages with standardized fields.
// It will return immediately if Debug logging is not enabled.
func dumpMessages(logger *slog.Logger, round int, msgs []*schema.Message) {
	if !logger.Enabled(context.Background(), slog.LevelDebug) {
		return
	}
	lg := logger.With("component", "agent.message_dump", "round", round)
	lg.Debug("context.messages.dump.start", "messages.count", len(msgs))
	for _, m := range msgs {
		dumpMessage(lg, m)
	}
	lg.Debug("context.messages.dump.end")
}

func dumpMessage(logger *slog.Logger, m *schema.Message) {
	switch m.Role {
	case schema.System:
		logger.Debug("message.system",
			"role", string(m.Role),
			"name", m.Name,
			"content.chars", len(m.Content))

	case schema.User:
		logger.Debug("message.user",
			"role", string(m.Role),
			"name", m.Name,
			"content.chars", len(m.Content),
			"content.preview", utf8util.Ellipsis(m.Content, 160))
		return

	case schema.Assistant:
		logger.Debug("message.assistant",
			"role", string(m.Role),
			"name", m.Name,
			"tool.calls", len(m.ToolCalls),
			"content.chars", len(m.Content),
			"content.preview", utf8util.Ellipsis(m.Content, 160))
	}

	switch m.Role {
	case schema.Assistant:
		if len(m.ToolCalls) > 0 {
			logger.Debug("context.tool_calls.dump.start", "tool.calls", len(m.ToolCalls))
			for i, t := range m.ToolCalls {
				callLogger := logger.With("call.index", i)
				logToolCall(callLogger, &t, "tool.dump")
			}
			logger.Debug("context.tool_calls.dump.end")
		}

	case schema.Tool:
		logger.Debug("message.tool",
			"role", string(m.Role),
			"name", m.Name,
			"tool.name", m.ToolName,
			"content.chars", len(m.Content),
			"content.preview", utf8util.Ellipsis(m.Content, 200))

	}
}

// logToolCall emits a standardized log line for a tool call at the appropriate level.
// It defaults to Debug unless opts includes an error, which elevates to Error.
// Message string can be provided via opts as well.
func logToolCall(logger *slog.Logger, t *schema.ToolCall, opts ...any) {
	level := slog.LevelDebug
	msg := "tool.call"
	var err error

	for _, o := range opts {
		switch v := o.(type) {
		case error:
			level = slog.LevelError
			err = v
		case string:
			msg = v
		}
	}

	attrs := []any{
		"tool.call_id", t.ID,
		"tool.type", t.Type,
		"tool.name", t.Function.Name,
		"args.len", len(t.Function.Arguments),
		"args.preview", redact(t.Function.Arguments, 200),
	}

	if err != nil {
		attrs = append(attrs, "error", err)
	}

	logger.Log(context.Background(), level, msg, attrs...)
}

// toolCallLogger returns a child logger with consistent context fields for a tool call.
func toolCallLogger(base *slog.Logger, round, idx int, t schema.ToolCall) *slog.Logger {
	return base.With(
		"round", round,
		"call.index", idx,
		"tool.call_id", t.ID,
		"tool.name", t.Function.Name,
		"tool.type", t.Type,
	)
}

// redact returns a safely truncated preview of s.
func redact(s string, n int) string { return utf8util.Ellipsis(s, n) }

// enrichMetrics attaches metrics as metrics.<key> fields to the log attributes.
func enrichMetrics(attrs []any, metrics map[string]int) []any {
	if len(metrics) == 0 {
		return attrs
	}
	for k, v := range metrics {
		attrs = append(attrs, "metrics."+k, v)
	}
	return attrs
}
