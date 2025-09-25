package agent

import (
	"fmt"

	"github.com/cloudwego/eino/schema"
	"github.com/rs/zerolog/log"
)

func dumpMessages(round int, msgs []*schema.Message) {
	log.Debug().Int("round", round).Msg("BEGIN MESSAGE DUMP -->")
	for _, m := range msgs {
		dumpMessage(m)
	}
	log.Debug().Int("round", round).Msg("<-- END MESSAGE DUMP")
}

func dumpMessage(m *schema.Message) {
	switch m.Role {
	case schema.System:
		log.Debug().
			Str("role", string(m.Role)).
			Str("name", m.Name).
			Msg(fmt.Sprintf("System prompt (%d chars)", len(m.Content)))

	case schema.User:
		fallthrough

	case schema.Assistant:
		log.Debug().
			Str("role", string(m.Role)).
			Str("name", m.Name).
			Msg(m.Content)
	}

	switch m.Role {
	case schema.Assistant:
		if len(m.ToolCalls) > 0 {
			log.Debug().Msg("BEGIN TOOL CALL DUMP -->")
			for _, t := range m.ToolCalls {
				dumpToolCall(&t)
			}
			log.Debug().Msg("<-- END TOOL CALL DUMP")
		}

	case schema.Tool:
		log.Debug().
			Str("role", string(m.Role)).
			Str("name", m.Name).
			Str("tool.name", m.ToolName).
			Msg(m.Content)

	}
}

func dumpToolCall(t *schema.ToolCall, opts ...any) {
	logging := log.Debug()

	var msg = "Tool call"
	for _, o := range opts {
		switch v := o.(type) {
		case error:
			logging = log.Error().Err(v)
		case string:
			msg = v
		}
	}

	logging.
		Str("tool.id", t.ID).
		Str("tool.type", t.Type).
		Str("tool.name", t.Function.Name).
		Str("tool.arguments", t.Function.Arguments).
		Msg(msg)
}
