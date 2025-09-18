package chat

import (
	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
)

type Transcript struct {
	Messages   []*Message
	TotalUsage modelclient.TokenUsage
}

func (t *Transcript) Empty() bool {
	return len(t.Messages) == 0
}

func (t *Transcript) Append(m *Message) int {
	idx := len(t.Messages)
	t.Messages = append(t.Messages, m)
	if a, ok := m.AsAssistant(); ok && a.Meta.Usage != nil {
		t.TotalUsage.Input += a.Meta.Usage.Input
		t.TotalUsage.Cached += a.Meta.Usage.Cached
		t.TotalUsage.Output += a.Meta.Usage.Output
	}
	return idx
}

func (t *Transcript) Context() []*schema.Message {
	out := make([]*schema.Message, 0, len(t.Messages))
	for _, m := range t.Messages {
		if m != nil && m.Data != nil {
			out = append(out, m.Data)
		}
	}
	return out
}
