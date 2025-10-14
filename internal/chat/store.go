package chat

import (
	"sync"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
)

// InMemoryStore provides in-memory conversation storage.
// Consumers define their own interfaces for this concrete type.
type InMemoryStore struct {
	mu         sync.RWMutex
	messages   []*Message
	totalUsage types.TokenUsage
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
	s.totalUsage = types.TokenUsage{}

	return nil
}

func (s *InMemoryStore) TotalUsage() types.TokenUsage {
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
