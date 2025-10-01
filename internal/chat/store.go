package chat

import (
	"sync"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
)

var _ TranscriptStore = (*InMemoryStore)(nil)

// TranscriptStore manages conversation state with thread-safe operations
type TranscriptStore interface {
	// Context returns the full ordered message history for model consumption
	Context() []*schema.Message

	// Append atomically adds messages to the transcript
	Append(msgs ...*Message) error

	// Reset clears all messages and resets usage
	Reset() error

	// TotalUsage returns cumulative token usage
	TotalUsage() modelclient.TokenUsage

	// Messages returns a read-only copy of all messages
	Messages() []*Message
}

// InMemoryStore implements TranscriptStore with in-memory storage
type InMemoryStore struct {
	mu         sync.RWMutex
	messages   []*Message
	totalUsage modelclient.TokenUsage
}

// NewInMemoryStore creates a new in-memory transcript store
func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{
		messages: make([]*Message, 0),
	}
}

func (s *InMemoryStore) Context() []*schema.Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]*schema.Message, 0, len(s.messages))
	for _, m := range s.messages {
		if m != nil && m.Data != nil {
			out = append(out, m.Data)
		}
	}
	return out
}

func (s *InMemoryStore) Append(msgs ...*Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, m := range msgs {
		s.messages = append(s.messages, m)
		if a, ok := m.AsAssistant(); ok && a.Meta.Usage != nil {
			s.totalUsage.Input += a.Meta.Usage.Input
			s.totalUsage.Cached += a.Meta.Usage.Cached
			s.totalUsage.Output += a.Meta.Usage.Output
		}
	}

	return nil
}

func (s *InMemoryStore) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.messages = make([]*Message, 0)
	s.totalUsage = modelclient.TokenUsage{}

	return nil
}

func (s *InMemoryStore) TotalUsage() modelclient.TokenUsage {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.totalUsage
}

func (s *InMemoryStore) Messages() []*Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Return a shallow copy to prevent external modification
	msgs := make([]*Message, len(s.messages))
	copy(msgs, s.messages)
	return msgs
}
