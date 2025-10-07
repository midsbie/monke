package transcript

import (
	"context"
	"sync"
)

type Snapshot struct {
	From Seq // inclusive
	To   Seq // exclusive
	Ev   []Event
}

type Change struct {
	From Seq // inclusive
	To   Seq // exclusive
}

// Store is an append-only event log with change notifications.
type Store interface {
	Append(ev Event)
	AppendMany(evs ...Event)
	Reset()

	ReadRange(from, to Seq) []Event
	Last() Seq
	Snapshot() Snapshot

	Subscribe(ctx context.Context) (<-chan Change, error)
}

// MemStore is an in-memory implementation of Store.
type MemStore struct {
	mu sync.RWMutex
	ev []Event
	// seq numbers events; seq of first element is 0
	subsMu sync.Mutex
	subs   map[chan Change]struct{}
}

func NewMemStore() *MemStore { return &MemStore{subs: make(map[chan Change]struct{})} }

func (s *MemStore) Append(ev Event) { s.AppendMany(ev) }

func (s *MemStore) AppendMany(evs ...Event) {
	if len(evs) == 0 {
		return
	}
	s.mu.Lock()
	from := Seq(len(s.ev))
	s.ev = append(s.ev, evs...)
	to := Seq(len(s.ev))
	s.mu.Unlock()
	s.broadcast(Change{From: from, To: to})
}

func (s *MemStore) Reset() {
	s.mu.Lock()
	s.ev = nil
	s.mu.Unlock()
	s.broadcast(Change{From: 0, To: 0})
}

func (s *MemStore) ReadRange(from, to Seq) []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	start := int(from)
	end := int(to)
	if start < 0 {
		start = 0
	}
	if end > len(s.ev) {
		end = len(s.ev)
	}
	if start > end {
		start = end
	}
	out := make([]Event, end-start)
	copy(out, s.ev[start:end])
	return out
}

func (s *MemStore) Last() Seq {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Seq(len(s.ev))
}

func (s *MemStore) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Event, len(s.ev))
	copy(out, s.ev)
	return Snapshot{From: 0, To: Seq(len(out)), Ev: out}
}

func (s *MemStore) Subscribe(ctx context.Context) (<-chan Change, error) {
	ch := make(chan Change, 8)
	s.subsMu.Lock()
	s.subs[ch] = struct{}{}
	s.subsMu.Unlock()
	go func() {
		<-ctx.Done()
		s.subsMu.Lock()
		delete(s.subs, ch)
		close(ch)
		s.subsMu.Unlock()
	}()
	return ch, nil
}

func (s *MemStore) broadcast(c Change) {
	s.subsMu.Lock()
	defer s.subsMu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- c:
		default: /* drop if slow */
		}
	}
}
