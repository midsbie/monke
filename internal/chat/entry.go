package chat

import (
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/types"
)

type Entry struct {
	ID      TurnID
	Message *schema.Message
	Meta    Meta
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

func NewEntry(id TurnID, msg *schema.Message, meta Meta) *Entry {
	return &Entry{ID: id, Message: msg, Meta: meta}
}

func NewUserEntry(id TurnID, content string, at time.Time) *Entry {
	return &Entry{
		ID:      id,
		Message: schema.UserMessage(strings.TrimSpace(content)),
		Meta:    Meta{CreatedAt: at},
	}
}

func NewAssistantEntry(id TurnID, message *schema.Message, usage types.TokenUsage) *Entry {
	u := usage
	return &Entry{
		ID:      id,
		Message: message,
		Meta:    Meta{CreatedAt: time.Now(), Usage: &u},
	}
}

func (m *Entry) Text() string {
	if m == nil {
		return ""
	}

	return modelclient.TextFromMessage(m.Message)
}

func (m *Entry) IsAssistant() bool {
	return m != nil && m.Message.Role == schema.Assistant
}
