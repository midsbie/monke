package chat

import (
	"errors"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/types"
)

type Message struct {
	ID   TurnID
	Data *schema.Message

	Meta Meta
}

type Meta struct {
	CreatedAt time.Time
	Duration  time.Duration     // model latency when applicable
	Usage     *types.TokenUsage // assistant only

	Tool  *ToolMeta  // tool role only
	Error *ErrorMeta // failure turns (tool/model)
}

type ToolMeta struct {
	ToolCallID  string
	Terminating bool
}

type ErrorMeta struct {
	Msg         string
	Recoverable bool
}

func NewMessage(id TurnID, msg *schema.Message, meta Meta) *Message {
	return &Message{ID: id, Data: msg, Meta: meta}
}

func NewUserMessage(id TurnID, content string, at time.Time) *Message {
	return &Message{ID: id, Data: schema.UserMessage(strings.TrimSpace(content)), Meta: Meta{CreatedAt: at}}
}

func (m *Message) Text() string {
	if m == nil {
		return ""
	}

	return modelclient.TextFromMessage(m.Data)
}

func (m *Message) AsAssistant() (*AssistantView, bool) {
	if m != nil && m.Data.Role == schema.Assistant {
		return &AssistantView{m}, true
	}
	return nil, false
}

func (m *Message) AsTool() (*ToolView, bool) {
	if m != nil && m.Data.Role == schema.Tool && m.Meta.Tool != nil {
		return &ToolView{m}, true
	}
	return nil, false
}

type AssistantView struct{ *Message }

func (v AssistantView) Usage() types.TokenUsage {
	if v.Meta.Usage == nil {
		return types.TokenUsage{}
	}
	return *v.Meta.Usage
}

func (v AssistantView) MergeUsage(delta types.TokenUsage) {
	if v.Meta.Usage == nil {
		u := delta
		v.Meta.Usage = &u
	} else {
		v.Meta.Usage.Input += delta.Input
		v.Meta.Usage.Cached += delta.Cached
		v.Meta.Usage.Output += delta.Output
	}
}

type ToolView struct{ *Message }

func (v ToolView) ToolCallID() string { return v.Meta.Tool.ToolCallID }
func (v ToolView) Terminating() bool  { return v.Meta.Tool.Terminating }

// Validate applies cheap runtime guards for dev/test builds.
func (m *Message) Validate() error {
	if m == nil || m.Data == nil {
		return errors.New("nil message payload")
	}

	switch m.Data.Role {
	case schema.Assistant:
		// Usage allowed; Tool must be nil.
		if m.Meta.Tool != nil {
			return errors.New("assistant message must not have ToolMeta")
		}
	case schema.Tool:
		if m.Meta.Tool == nil {
			return errors.New("tool message missing ToolMeta")
		}
	default:
		// user/system: no Usage, no ToolMeta.
		if m.Meta.Usage != nil {
			return errors.New("non-assistant message must not have Usage")
		}
		if m.Meta.Tool != nil {
			return errors.New("non-tool message must not have ToolMeta")
		}
	}
	return nil
}
