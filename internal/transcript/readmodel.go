package transcript

import (
	"context"
	"sync"
	"time"
)

type EntryID uint64

type Kind int

const (
	KUser Kind = iota + 1
	KAssistant
	KTool
	KStatus
	KSystem
	KError
)

type ToolState int

const (
	ToolPending ToolState = iota + 1
	ToolRunning
	ToolDone
)

// Entry is an immutable value object for rendering
type Entry interface {
	ID() EntryID
	Kind() Kind
}

type (
	User struct {
		id   EntryID
		Text string
		At   time.Time
	}
	Assistant struct {
		id   EntryID
		Text string
		At   time.Time
	}
	Tool struct {
		id           EntryID
		CorrID, Name string
		State        ToolState
		Preview      string
		Summary      string
		Output       string
		Ms           int64
		Metrics      map[string]int
		At           time.Time
	}
	StatusEntry struct {
		id   EntryID
		Code StatusKind
		At   time.Time
	}
	SystemEntry struct {
		id   EntryID
		Text string
		At   time.Time
	}
	ErrorEntry struct {
		id  EntryID
		Msg string
		At  time.Time
	}
)

func (e User) ID() EntryID        { return e.id }
func (e User) Kind() Kind         { return KUser }
func (e Assistant) ID() EntryID   { return e.id }
func (e Assistant) Kind() Kind    { return KAssistant }
func (e Tool) ID() EntryID        { return e.id }
func (e Tool) Kind() Kind         { return KTool }
func (e StatusEntry) ID() EntryID { return e.id }
func (e StatusEntry) Kind() Kind  { return KStatus }
func (e SystemEntry) ID() EntryID { return e.id }
func (e SystemEntry) Kind() Kind  { return KSystem }
func (e ErrorEntry) ID() EntryID  { return e.id }
func (e ErrorEntry) Kind() Kind   { return KError }

// Constructors to build immutable entry values from outside the package
func NewUser(id EntryID, text string, at time.Time) User {
	return User{id: id, Text: text, At: at}
}

func NewAssistant(id EntryID, text string, at time.Time) Assistant {
	return Assistant{id: id, Text: text, At: at}
}

func NewTool(id EntryID, corrID, name string, state ToolState, preview, summary, output string, ms int64, metrics map[string]int, at time.Time) Tool {
	return Tool{id: id, CorrID: corrID, Name: name, State: state, Preview: preview, Summary: summary, Output: output, Ms: ms, Metrics: metrics, At: at}
}

// StatusKind enumerates well-known status entry types for rendering
type StatusKind int

const (
	StatusDone                  = iota + 1 // Generic completion message
	StatusAgentStoppedMaxRounds            // Specific agent termination message
	StatusCancelled                        // User or system cancellation
)

// NewStatusEntry constructs a status entry with an explicit kind and optional text
func NewStatusEntry(id EntryID, kind StatusKind, at time.Time) StatusEntry {
	return StatusEntry{id: id, Code: kind, At: at}
}

func NewSystemEntry(id EntryID, text string, at time.Time) SystemEntry {
	return SystemEntry{id: id, Text: text, At: at}
}

func NewErrorEntry(id EntryID, msg string, at time.Time) ErrorEntry {
	return ErrorEntry{id: id, Msg: msg, At: at}
}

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

		m.subsMu.Lock()
		defer m.subsMu.Unlock()

		for i, c := range m.subs {
			if c == ch {
				m.unsubscribeAt(i)
				break
			}
		}
	}()

	return ch
}

func (m *MemReadModel) Unsubscribe(ch <-chan struct{}) bool {
	m.subsMu.Lock()
	defer m.subsMu.Unlock()

	for i, c := range m.subs {
		if c == ch {
			m.unsubscribeAt(i)
			return true
		}
	}

	return false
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

// Assumes m.subsMu is locked
func (m *MemReadModel) unsubscribeAt(i int) {
	ch := m.subs[i]
	m.subs = append(m.subs[:i], m.subs[i+1:]...)
	close(ch)
}
