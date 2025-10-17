package transcript

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/midsbie/monke/internal/types"
)

// Seq is a monotonically increasing sequence identifier for snapshots.
// It is local to the read-model and never leaks canonical event indices.
type Seq uint64

// Slice is the immutable snapshot read by UIs
type Slice struct {
	Items []Entry
	Seq   Seq
	// Derived UI-friendly signals
	Busy          bool
	Usage         types.TokenUsage
	Msgs          types.MessageCounters
	OpenAssistant string // current open assistant text (not yet finalized)
}

// Delta carries minimal updates for incremental rendering.
type Delta struct {
	Appended       []Entry       // newly appended entries in order
	Updated        map[int]Entry // sparse in-place updates by index
	Busy           *bool
	Usage          *types.TokenUsage
	Msgs           *types.MessageCounters
	OpenAsstAppend string
	OpenAsstReset  bool
	Full           bool // true when delta represents a full snapshot refresh
}

// AsDelta converts a full snapshot into a Delta representing the entire state
// as fresh appends plus current header values. This allows consumers to reuse
// incremental rendering paths for first paint without duplicating logic.
func (s Slice) AsDelta() Delta {
	d := Delta{
		Appended:       make([]Entry, len(s.Items)),
		Updated:        nil,
		Busy:           func() *bool { b := s.Busy; return &b }(),
		Usage:          func() *types.TokenUsage { u := s.Usage; return &u }(),
		Msgs:           func() *types.MessageCounters { m := s.Msgs; return &m }(),
		OpenAsstAppend: s.OpenAssistant,
		OpenAsstReset:  true,
		Full:           true,
	}
	copy(d.Appended, s.Items)
	return d
}

// ReadModel allows pulling a coherent snapshot and subscribing to updates.
// Snapshot is intended for first paint only; subsequent updates are delivered as deltas.
type ReadModel interface {
	Snapshot() Slice
	Subscribe(ctx context.Context) <-chan Delta
	Unsubscribe(ch <-chan Delta) bool
}

var _ ReadModel = (*MemReadModel)(nil)

// In-memory read model implementation that is updated by projector
type MemReadModel struct {
	subsMu sync.Mutex
	subs   []chan Delta
	// For first paint only; published rarely via PublishInitial.
	snap atomic.Value // stores Slice
	opts memReadModelOpts
}

type memReadModelOpts struct {
	subBufCap int
}

type memReadModelOptFn func(*memReadModelOpts)

func NewMemReadModel(opts ...memReadModelOptFn) *MemReadModel {
	o := &memReadModelOpts{
		subBufCap: 16,
	}
	for _, opt := range opts {
		opt(o)
	}

	return &MemReadModel{opts: *o}
}

func WithDefaultBuffer(n int) memReadModelOptFn {
	if n < 1 {
		n = 1
	}
	return func(o *memReadModelOpts) { o.subBufCap = n }
}

func (m *MemReadModel) Snapshot() Slice {
	v := m.snap.Load()
	if v == nil {
		// zero value; return empty slice
		return Slice{}
	}

	out := v.(Slice)
	// deep copy entries slice; entries themselves are immutable
	items := make([]Entry, len(out.Items))
	copy(items, out.Items)
	out.Items = items
	return out
}

// Set sets the current snapshot; intended for initial state only.
func (m *MemReadModel) Set(s Slice) { m.snap.Store(s) }

func (m *MemReadModel) Subscribe(ctx context.Context) <-chan Delta {
	return m.SubscribeWithCap(ctx, m.opts.subBufCap)
}

func (m *MemReadModel) SubscribeWithCap(ctx context.Context, cap int) <-chan Delta {
	ch := make(chan Delta, cap)
	m.subsMu.Lock()
	m.subs = append(m.subs, ch)
	m.subsMu.Unlock()

	go func() {
		<-ctx.Done()
		_ = m.unsubscribe(ch)
	}()

	return ch
}

func (m *MemReadModel) Unsubscribe(ch <-chan Delta) bool {
	return m.unsubscribe(ch)
}

// Publish fan-outs a delta to all subscribers without blocking.
func (m *MemReadModel) Publish(d Delta) {
	m.subsMu.Lock()
	for _, ch := range m.subs {
		select {
		case ch <- d:
		default:
		}
	}
	m.subsMu.Unlock()
}

func (m *MemReadModel) unsubscribe(ch <-chan Delta) bool {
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
