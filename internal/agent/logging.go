package agent

import (
	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/utf8util"
	"github.com/rs/zerolog"
)

// dumpMessages logs a debug dump of messages with standardized fields.
// It will return immediately if Debug logging is not enabled.
func dumpMessages(logger zerolog.Logger, round int, msgs []*schema.Message) {
	if !logger.Debug().Enabled() {
		return
	}
	lg := logger.With().Str("component", "agent.message_dump").Int("round", round).Logger()
	lg.Trace().Int("messages.count", len(msgs)).Msg("context.messages.dump.start")
	for _, m := range msgs {
		dumpMessage(lg, m)
	}
	lg.Trace().Msg("context.messages.dump.end")
}

func dumpMessage(logger zerolog.Logger, m *schema.Message) {
	switch m.Role {
	case schema.System:
		logger.Trace().
			Str("role", string(m.Role)).
			Str("name", m.Name).
			Int("content.chars", len(m.Content)).
			Msg("message.system")

	case schema.User:
		logger.Trace().
			Str("role", string(m.Role)).
			Str("name", m.Name).
			Int("content.chars", len(m.Content)).
			Str("content.preview", utf8util.Ellipsis(m.Content, 160)).
			Msg("message.user")
		return

	case schema.Assistant:
		logger.Trace().
			Str("role", string(m.Role)).
			Str("name", m.Name).
			Int("tool.calls", len(m.ToolCalls)).
			Int("content.chars", len(m.Content)).
			Str("content.preview", utf8util.Ellipsis(m.Content, 160)).
			Msg("message.assistant")
	}

	switch m.Role {
	case schema.Assistant:
		if len(m.ToolCalls) > 0 {
			logger.Trace().Int("tool.calls", len(m.ToolCalls)).Msg("context.tool_calls.dump.start")
			for i, t := range m.ToolCalls {
				callLogger := logger.With().Int("call.index", i).Logger()
				logToolCall(callLogger, &t, "tool.dump")
			}
			logger.Trace().Msg("context.tool_calls.dump.end")
		}

	case schema.Tool:
		logger.Trace().
			Str("role", string(m.Role)).
			Str("name", m.Name).
			Str("tool.name", m.ToolName).
			Int("content.chars", len(m.Content)).
			Str("content.preview", utf8util.Ellipsis(m.Content, 200)).
			Msg("message.tool")

	}
}

// logToolCall emits a standardized log line for a tool call at the appropriate level.
// It defaults to Debug unless opts includes an error, which elevates to Error.
// Message string can be provided via opts as well.
func logToolCall(logger zerolog.Logger, t *schema.ToolCall, opts ...any) {
	l := logger.Debug()

	var msg = "tool.call"
	for _, o := range opts {
		switch v := o.(type) {
		case error:
			l = logger.Error().Err(v)
		case string:
			msg = v
		}
	}

	l.
		Str("tool.call_id", t.ID).
		Str("tool.type", t.Type).
		Str("tool.name", t.Function.Name).
		Int("args.len", len(t.Function.Arguments)).
		Str("args.preview", redact(t.Function.Arguments, 200)).
		Msg(msg)
}

// toolCallLogger returns a child logger with consistent context fields for a tool call.
func toolCallLogger(base zerolog.Logger, round, idx int, t schema.ToolCall) zerolog.Logger {
	return base.With().
		Int("round", round).
		Int("call.index", idx).
		Str("tool.call_id", t.ID).
		Str("tool.name", t.Function.Name).
		Str("tool.type", t.Type).
		Logger()
}

// redact returns a safely truncated preview of s.
func redact(s string, n int) string { return utf8util.Ellipsis(s, n) }

// enrichMetrics attaches metrics as metrics.<key> fields to the provided event.
func enrichMetrics(e *zerolog.Event, metrics map[string]int) *zerolog.Event {
	if e == nil || len(metrics) == 0 {
		return e
	}
	for k, v := range metrics {
		e = e.Int("metrics."+k, v)
	}
	return e
}
