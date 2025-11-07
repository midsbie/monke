package transcript

import (
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

type activeTools struct {
	mu    sync.RWMutex
	order []string
	tools map[string]Tool
}

func newActiveTools() activeTools {
	return activeTools{order: nil, tools: make(map[string]Tool)}
}

func (at *activeTools) reset() {
	at.mu.Lock()
	defer at.mu.Unlock()

	at.order = at.order[0:0]
	at.tools = make(map[string]Tool)
}

// add adds a new tool. It returns true if the tool was newly added.
func (at *activeTools) add(t Tool) bool {
	at.mu.Lock()
	defer at.mu.Unlock()

	if _, ok := at.tools[t.CorrID]; ok {
		return false
	}

	at.order = append(at.order, t.CorrID)
	at.tools[t.CorrID] = t
	return true
}

// start adds or updates a running tool. It returns true if the tool was newly added.
func (at *activeTools) start(t Tool) bool {
	at.mu.Lock()
	defer at.mu.Unlock()

	if _, ok := at.tools[t.CorrID]; !ok {
		at.order = append(at.order, t.CorrID)
		at.tools[t.CorrID] = t
		return true
	}

	at.tools[t.CorrID] = t
	return false
}

// end updates a completed tool. It returns true if the tool was found and updated.
func (at *activeTools) end(corrID, summary, output string, metrics map[string]int, endAt time.Time) bool {
	at.mu.Lock()
	defer at.mu.Unlock()

	t, ok := at.tools[corrID]
	if !ok {
		return false
	}

	t.State = ToolDone
	t.Summary = summary
	t.Output = output
	t.Metrics = metrics
	t.EndAt = endAt
	at.tools[corrID] = t
	return true
}

func (at *activeTools) cancel() {
	at.mu.Lock()
	defer at.mu.Unlock()

	for k, t := range at.tools {
		if t.State.IsRunning() {
			t.State = ToolCanceled
			at.tools[k] = t
		}
	}
}

func (at *activeTools) Entries() []Entry {
	at.mu.RLock()
	defer at.mu.RUnlock()

	out := make([]Entry, 0, len(at.order))
	for _, id := range at.order {
		if t, ok := at.tools[id]; ok {
			out = append(out, t)
		}
	}
	return out
}

type delta struct {
	from  int // inclusive
	to    int // exclusive
	Reset bool
}

type committedEntries struct {
	mu    sync.RWMutex
	items []Entry
	ch    chan delta
}

func newCommittedEntries() *committedEntries {
	return &committedEntries{
		items: []Entry{},
		ch:    make(chan delta, 16),
	}
}

func (ce *committedEntries) Entries() []Entry {
	ce.mu.RLock()
	defer ce.mu.RUnlock()

	out := make([]Entry, len(ce.items))
	copy(out, ce.items)
	return out
}

func (ce *committedEntries) Snapshot(d delta) []Entry {
	ce.mu.RLock()
	defer ce.mu.RUnlock()

	from := max(0, d.from)
	to := min(d.to, len(ce.items))
	if from > to {
		from = to
	}
	out := make([]Entry, to-from)
	copy(out, ce.items[from:to])
	return out
}

func (ce *committedEntries) commit(e ...Entry) {
	ce.mu.Lock()
	from := len(ce.items)
	ce.items = append(ce.items, e...)
	to := len(ce.items)
	ce.mu.Unlock()

	ce.notify(delta{from: from, to: to, Reset: false})
}

func (ce *committedEntries) reset() {
	ce.mu.Lock()
	ce.items = ce.items[0:0]
	ce.mu.Unlock()

	ce.notify(delta{from: 0, to: 0, Reset: true})
}

func (ce *committedEntries) notify(snapshot delta) {
	select {
	case ce.ch <- snapshot:
	default:
	}
}

type ActiveRound interface {
	AssistantResponse() (string, bool)
	Tools() []Entry
}

type activeRound struct {
	mu    sync.RWMutex // guard for assistantResponse
	tools activeTools
	buf   *strings.Builder
	ch    chan struct{}
}

func newActiveRound() *activeRound {
	return &activeRound{
		tools: newActiveTools(),
		ch:    make(chan struct{}, 16),
	}
}

func (r *activeRound) AssistantResponse() (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.buf == nil {
		return "", false
	}
	return r.buf.String(), true
}

func (r *activeRound) Tools() []Entry {
	// Deliberately relying on activeTools' own mu for locking.
	return r.tools.Entries()
}

func (r *activeRound) appendAssistantChunk(c string) {
	r.mu.Lock()
	if r.buf == nil {
		r.buf = &strings.Builder{}
	}
	_, _ = r.buf.WriteString(c)
	r.mu.Unlock()
	r.notify()
}

func (r *activeRound) clearAssistantResponse() {
	r.mu.Lock()
	r.buf = nil
	r.mu.Unlock()
}

func (r *activeRound) reset() {
	r.mu.Lock()
	r.buf = nil
	r.mu.Unlock()
	r.tools.reset()
	r.notify()
}

func (r *activeRound) notify() {
	select {
	case r.ch <- struct{}{}:
	default:
	}
}

type txn struct {
	items []Entry
}

func (t *txn) add(e Entry) {
	t.items = append(t.items, e)
}

type Model struct {
	mu               sync.Mutex
	committedEntries *committedEntries
	activeRound      *activeRound

	Running bool
	Usage   types.TokenUsage
	Msgs    types.MessageCounters

	// id generation (epoch<<32 | seq)
	epoch   uint32
	nextSeq uint32
}

func NewModel() *Model {
	return &Model{
		committedEntries: newCommittedEntries(),
		activeRound:      newActiveRound(),
	}
}

func (m *Model) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.Running = false
	m.Usage = types.TokenUsage{}
	m.Msgs = types.MessageCounters{}
	m.epoch++
	m.nextSeq = 0

	m.committedEntries.reset()
	m.activeRound.reset()
}

func (m *Model) Apply(ev events.Event) {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch e := ev.(type) {
	case events.TurnBeginEvent:
		m.beginTurn(e.At)
	}

	if !m.Running {
		slog.Warn("received event while not running; ignoring", "event", ev)
		return
	}

	switch e := ev.(type) {
	case events.TurnEndEvent:
		m.endTurn(e.StopReason, e.At)

	case events.SystemEvent:
		m.addSystemText(e)

	case events.UserTextEvent:
		m.addUserText(e)

	case events.AssistantChunkEvent:
		m.addAssistantTextChunk(e)

	case events.ToolAuthRequestEvent:
		m.addToolPending(e)

	case events.ToolCallStartEvent:
		m.addToolStart(e)

	case events.ToolResultEvent:
		m.addToolEnded(e)

	case events.ErrorEvent:
		m.addError(e)

	default:
		slog.Warn("unhandled event type in transcript model Apply", "event", e)
	}
}

func (m *Model) nextEntryID() EntryID {
	id := (uint64(m.epoch) << 32) | uint64(m.nextSeq)
	m.nextSeq++
	return EntryID(id)
}

func (m *Model) tx() *txn {
	return &txn{items: []Entry{}}
}

func (m *Model) commitTx(tx *txn) {
	m.committedEntries.commit(tx.items...)
}

func (m *Model) commitAssistant(tx *txn, at time.Time) bool {
	r, ok := m.activeRound.AssistantResponse()
	if !ok {
		return false
	}

	if r != "" {
		ent := NewAssistant(m.nextEntryID(), r, at)
		m.Msgs.Assistant++
		tx.add(ent)
	}

	m.activeRound.clearAssistantResponse()
	m.activeRound.notify()
	return true
}

func (m *Model) beginTurn(at time.Time) {
	m.endTurn(types.StopReasonCancelled, at)
	m.Running = true
}

func (m *Model) endTurn(stopReason types.StopReason, at time.Time) {
	m.endRound(at)

	if m.Running {
		m.committedEntries.commit(NewStatusEntry(m.nextEntryID(), stopReason, at))
		m.Running = false
	}
}

func (m *Model) beginRound(at time.Time) {
	m.endRound(at)
}

func (m *Model) endRound(at time.Time) {
	tx := m.tx()
	_ = m.commitAssistant(tx, at)

	m.activeRound.tools.cancel()
	for _, e := range m.activeRound.tools.Entries() {
		tx.add(e)
	}

	// The following is not an oversight: we do want to clear the active round state before
	// committing the transcript.
	m.activeRound.reset()
	m.commitTx(tx)
}

func (m *Model) addSystemText(e events.SystemEvent) {
	m.endRound(e.At)
	m.committedEntries.commit(NewSystemEntry(m.nextEntryID(), e.Text, e.At))
}

func (m *Model) addUserText(e events.UserTextEvent) {
	m.endRound(e.At)
	m.committedEntries.commit(NewUser(m.nextEntryID(), e.Text, e.At))
	m.Msgs.User++
}

func (m *Model) addAssistantTextChunk(e events.AssistantChunkEvent) {
	if e.Text == "" {
		slog.Warn("empty assistant text chunk received; ignoring")
		return
	}
	if e.Meta != nil && e.Meta.Usage != nil {
		m.Usage.Add(e.Meta.Usage)
	}

	// By definition, a round always begins when the first assistant response chunk is received
	if _, ok := m.activeRound.AssistantResponse(); !ok {
		m.beginRound(e.At)
	}

	m.activeRound.appendAssistantChunk(e.Text)
}

func (m *Model) mutateTool(mut func(*txn)) {
	tx := m.tx()
	mut(tx)
	m.activeRound.notify()
	m.commitTx(tx)
}

func (m *Model) addToolPending(e events.ToolAuthRequestEvent) {
	m.mutateTool(func(tx *txn) {
		_ = m.commitAssistant(tx, e.At)
		t := NewToolPending(m.nextEntryID(), e.CallID, e.Name, e.Preview)
		if m.activeRound.tools.add(t) {
			m.Msgs.Tools++
		}
	})
}

func (m *Model) addToolStart(e events.ToolCallStartEvent) {
	m.mutateTool(func(tx *txn) {
		_ = m.commitAssistant(tx, e.At)
		t := NewToolRunning(m.nextEntryID(), e.CallID, e.Name, e.Preview, e.At)
		if m.activeRound.tools.start(t) {
			m.Msgs.Tools++
		}
	})
}

func (m *Model) addToolEnded(e events.ToolResultEvent) {
	m.mutateTool(func(tx *txn) {
		_ = m.commitAssistant(tx, e.At)
		if !m.activeRound.tools.end(e.CallID, e.Summary, e.Output, e.Metrics, e.At) {
			slog.Warn("tool result received for unknown tool call ID", "call_id", e.CallID)
		}
	})
}

func (m *Model) addError(e events.ErrorEvent) {
	msg := e.Message
	if msg == "" {
		msg = "unknown error"
	}
	m.committedEntries.commit(NewErrorEntry(m.nextEntryID(), msg, e.At))
}
