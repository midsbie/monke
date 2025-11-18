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
	entries    []*Entry
	totalUsage types.TokenUsage
}

// NewInMemoryStore creates a new in-memory transcript store
func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{
		entries: make([]*Entry, 0),
	}
}

func (s *InMemoryStore) Context() []*schema.Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]*schema.Message, 0, len(s.entries))
	for _, m := range s.entries {
		if m != nil && m.Message != nil {
			out = append(out, m.Message)
		}
	}
	return out
}

func (s *InMemoryStore) Append(entries ...*Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, e := range entries {
		s.entries = append(s.entries, e)
		if a, ok := e.AsAssistant(); ok && a.Meta.Usage != nil {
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

	s.entries = make([]*Entry, 0)
	s.totalUsage = types.TokenUsage{}

	return nil
}

func (s *InMemoryStore) TotalUsage() types.TokenUsage {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.totalUsage
}

func (s *InMemoryStore) Entries() []*Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Return a shallow copy to prevent external modification
	msgs := make([]*Entry, len(s.entries))
	copy(msgs, s.entries)
	return msgs
}
