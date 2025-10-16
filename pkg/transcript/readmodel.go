package transcript

import (
	"context"
	"sync"
	"sync/atomic"
)

// Slice is the immutable snapshot read by UIs
type Slice struct {
	Items []Entry
	Seq   Seq
	// Derived UI-friendly signals
	Busy          bool
	Usage         struct{ In, Out, Cached int }
	Msgs          struct{ User, Asst, Tool int }
	OpenAssistant string // current open assistant text (not yet finalized)
}

// ReadModel allows pulling a coherent snapshot and subscribing to updates
type ReadModel interface {
	Snapshot() Slice
	Subscribe(ctx context.Context) <-chan struct{}
	Unsubscribe(ch <-chan struct{}) bool
}

var _ ReadModel = (*MemReadModel)(nil)

// In-memory read model implementation that is updated by projector
type MemReadModel struct {
	mu     sync.RWMutex
	snap   Slice
	subsMu sync.Mutex
	subs   []chan struct{}
}

func NewMemReadModel() *MemReadModel { return &MemReadModel{} }

func (m *MemReadModel) Snapshot() Slice {
	m.mu.RLock()
	defer m.mu.RUnlock()
	// deep copy entries slice; entries themselves are immutable
	out := m.snap
	items := make([]Entry, len(out.Items))
	copy(items, out.Items)
	out.Items = items
	return out
}

func (m *MemReadModel) Subscribe(ctx context.Context) <-chan struct{} {
	ch := make(chan struct{}, 1)
	m.subsMu.Lock()
	m.subs = append(m.subs, ch)
	m.subsMu.Unlock()

	go func() {
		<-ctx.Done()
		m.unsubscribe(ch)
	}()

	return ch
}

func (m *MemReadModel) Unsubscribe(ch <-chan struct{}) bool {
	return m.unsubscribe(ch)
}

func (m *MemReadModel) Publish(s Slice) {
	m.mu.Lock()
	m.snap = s
	m.mu.Unlock()

	m.subsMu.Lock()
	defer m.subsMu.Unlock()

	for _, ch := range m.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (m *MemReadModel) unsubscribe(ch <-chan struct{}) bool {
	m.subsMu.Lock()
	defer m.subsMu.Unlock()

	for i, c := range m.subs {
		if c == ch {
			m.subs = append(m.subs[:i], m.subs[i+1:]...)
			close(c)
			return true
		}
	}

	return false
}
