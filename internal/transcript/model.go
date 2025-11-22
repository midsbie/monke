package transcript

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

type toolTracker struct {
	mu    sync.RWMutex
	order []string
	tools map[string]Tool
}

func newToolTracker() toolTracker {
	return toolTracker{order: nil, tools: make(map[string]Tool)}
}

func (tt *toolTracker) reset() {
	tt.mu.Lock()
	defer tt.mu.Unlock()

	tt.order = tt.order[0:0]
	tt.tools = make(map[string]Tool)
}

// add adds a new tool. It returns true if the tool was newly added.
func (tt *toolTracker) add(t Tool) bool {
	tt.mu.Lock()
	defer tt.mu.Unlock()

	if _, ok := tt.tools[t.CorrID]; ok {
		return false
	}

	tt.order = append(tt.order, t.CorrID)
	tt.tools[t.CorrID] = t
	return true
}

// start adds or updates a running tool. It returns true if the tool was newly added.
func (tt *toolTracker) start(t Tool) bool {
	tt.mu.Lock()
	defer tt.mu.Unlock()

	if _, ok := tt.tools[t.CorrID]; !ok {
		tt.order = append(tt.order, t.CorrID)
		tt.tools[t.CorrID] = t
		return true
	}

	tt.tools[t.CorrID] = t
	return false
}

// end updates a completed tool. It returns true if the tool was found and updated.
func (tt *toolTracker) end(corrID, summary, output string, metrics map[string]int, format types.ContentFormat, displayMode types.ToolDisplayMode, endAt time.Time) bool {
	tt.mu.Lock()
	defer tt.mu.Unlock()

	t, ok := tt.tools[corrID]
	if !ok {
		return false
	}

	// Not replacing PermissionText since it is only communicated on execution start
	t.State = ToolDone
	t.Summary = summary
	t.Output = output
	t.Metrics = metrics
	if format != "" {
		t.Format = format
	}
	if displayMode != 0 {
		t.DisplayMode = displayMode
	}
	t.EndAt = endAt
	tt.tools[corrID] = t
	return true
}

// cancel marks all running tools as canceled.
func (tt *toolTracker) cancel() {
	tt.mu.Lock()
	defer tt.mu.Unlock()

	for k, t := range tt.tools {
		if t.State.IsRunning() {
			t.State = ToolCanceled
			tt.tools[k] = t
		}
	}
}

// Entries returns all tracked tools in insertion order.
func (tt *toolTracker) Entries() []Entry {
	tt.mu.RLock()
	defer tt.mu.RUnlock()

	out := make([]Entry, 0, len(tt.order))
	for _, id := range tt.order {
		if t, ok := tt.tools[id]; ok {
			out = append(out, t)
		}
	}
	return out
}

// Stamp represents a range of committed entries.
type Stamp struct {
	From  int
	To    int
	Epoch uint32
}

type history struct {
	mu    sync.RWMutex
	items []Entry
	epoch uint32
	ch    chan Stamp
}

func newHistory() *history {
	return &history{
		items: []Entry{},
		ch:    make(chan Stamp, 16),
	}
}

// Updates returns a coalescing channel of committed-entry range updates.
func (h *history) Updates() <-chan Stamp { return h.ch }

// Last returns the last committed entry, or nil if none.
func (h *history) Last() Entry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if len(h.items) < 1 {
		return nil
	}

	return h.items[len(h.items)-1]
}

// Entries returns a copy of all committed entries.
func (h *history) Entries() []Entry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]Entry, len(h.items))
	copy(out, h.items)
	return out
}

// Snapshot returns a copy of items in [from, to).
func (h *history) Snapshot(from, to int) []Entry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	from = max(0, from)
	to = min(to, len(h.items))
	if from > to {
		from = to
	}
	out := make([]Entry, to-from)
	copy(out, h.items[from:to])
	return out
}

func (h *history) commit(e ...Entry) {
	if len(e) < 1 {
		return
	}

	h.mu.Lock()
	from := len(h.items)
	h.items = append(h.items, e...)
	to := len(h.items)
	h.mu.Unlock()

	h.notify(Stamp{From: from, To: to, Epoch: h.epoch})
}

func (h *history) reset(epoch uint32) {
	h.mu.Lock()
	h.items = h.items[0:0]
	h.epoch = epoch
	h.mu.Unlock()

	h.notify(Stamp{From: 0, To: 0, Epoch: epoch})
}

func (h *history) notify(snapshot Stamp) {
	select {
	case h.ch <- snapshot:
	default:
	}
}

// LiveRoundReader provides read access to the live, in-progress round.
type LiveRoundReader interface {
	Updates() <-chan struct{}
	AssistantResponse() (string, bool)
	Tools() []Entry
}

type liveRound struct {
	mu    sync.RWMutex // guard for assistantResponse
	tools toolTracker
	buf   *strings.Builder
	ch    chan struct{}
}

func newLiveRound() *liveRound {
	return &liveRound{
		tools: newToolTracker(),
		ch:    make(chan struct{}, 16),
	}
}

// Updates returns a coalescing signal channel for live-round changes.
func (lr *liveRound) Updates() <-chan struct{} { return lr.ch }

func (lr *liveRound) AssistantResponse() (string, bool) {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	if lr.buf == nil {
		return "", false
	}
	return lr.buf.String(), true
}

func (lr *liveRound) Tools() []Entry {
	// Deliberately relying on toolTracker's own mu for locking.
	return lr.tools.Entries()
}

func (lr *liveRound) appendAssistantChunk(c string) {
	lr.mu.Lock()
	if lr.buf == nil {
		lr.buf = &strings.Builder{}
	}
	_, _ = lr.buf.WriteString(c)
	lr.mu.Unlock()
	lr.notify()
}

func (lr *liveRound) clearAssistantResponse() {
	lr.mu.Lock()
	lr.buf = nil
	lr.mu.Unlock()
}

func (lr *liveRound) reset() {
	lr.mu.Lock()
	lr.buf = nil
	lr.mu.Unlock()
	lr.tools.reset()
	lr.notify()
}

func (lr *liveRound) notify() {
	select {
	case lr.ch <- struct{}{}:
	default:
	}
}

type txn struct {
	items []Entry
}

func (t *txn) add(e Entry) {
	t.items = append(t.items, e)
}

// HistoryReader provides read access to committed transcript history.
type HistoryReader interface {
	Updates() <-chan Stamp
	Snapshot(from, to int) []Entry
	Last() Entry
	Entries() []Entry
}

type TranscriptModel struct {
	mu               sync.Mutex
	committedEntries *history
	activeRound      *liveRound

	Running   bool
	Usage     types.TokenUsage
	Msgs      types.MessageCounters
	turnStart time.Time

	// id generation (epoch<<32 | seq)
	epoch   uint32
	nextSeq uint32

	// lifecycle
	closed    bool
	closeOnce sync.Once
}

func NewTranscriptModel() *TranscriptModel {
	return &TranscriptModel{
		committedEntries: newHistory(),
		activeRound:      newLiveRound(),
	}
}

func (m *TranscriptModel) Close() {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		defer m.mu.Unlock()

		// Flush any in-progress state into history before closing channels.
		m.endTurn(types.StopReasonCancelled, time.Now())

		close(m.committedEntries.ch)
		close(m.activeRound.ch)

		m.closed = true
	})
}

// History exposes the committed transcript history reader.
func (m *TranscriptModel) History() HistoryReader { return m.committedEntries }

// Round exposes the live, in-progress round reader.
func (m *TranscriptModel) Round() LiveRoundReader { return m.activeRound }

// TokenUsage returns the current token usage snapshot.
func (m *TranscriptModel) TokenUsage() types.TokenUsage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Usage
}

// MessageCounters returns current message counts.
func (m *TranscriptModel) MessageCounters() types.MessageCounters {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Msgs
}

func (m *TranscriptModel) Reset() {
	// No-op after close to avoid sending on closed channels
	if m.closed {
		slog.Debug("TranscriptModel.Reset called after Close; ignoring")
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	m.Running = false
	m.Usage = types.TokenUsage{}
	m.Msgs = types.MessageCounters{}
	m.turnStart = time.Time{}
	m.epoch++
	m.nextSeq = 0

	m.committedEntries.reset(m.epoch)
	m.activeRound.reset()
}

func (m *TranscriptModel) Apply(ev events.Event) {
	// No-op after close to avoid sending on closed channels
	if m.closed {
		slog.Debug("TranscriptModel.Apply called after Close; ignoring", "event", ev)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	// Do not process event if it requires a turn to be running
	if !m.Running {
		if _, ok := ev.(events.AlwaysEvent); !ok {
			slog.Warn("received event while not running; ignoring", "event", ev)
			return
		}
	}

	switch e := ev.(type) {
	case events.TurnBeginEvent:
		m.beginTurn(e.At)

	case events.TurnEndEvent:
		m.endTurn(e.StopReason, e.At)

	case events.SystemEvent:
		m.addSystemText(e)

	case events.UserTextEvent:
		m.addUserText(e)

	case events.ErrorEvent:
		m.addError(e)

	case events.AssistantChunkEvent:
		m.addAssistantTextChunk(e)

	case events.ToolAuthRequestEvent:
		m.addToolPending(e)

	case events.ToolCallStartEvent:
		m.addToolStart(e)

	case events.ToolResultEvent:
		m.addToolEnded(e)

	default:
		slog.Warn("unhandled event type in transcript model Apply", "event", e)
	}
}

func (m *TranscriptModel) nextEntryID() EntryID {
	id := (uint64(m.epoch) << 32) | uint64(m.nextSeq)
	m.nextSeq++
	return EntryID(id)
}

func (m *TranscriptModel) tx() *txn {
	return &txn{items: []Entry{}}
}

func (m *TranscriptModel) commitTx(tx *txn) {
	m.committedEntries.commit(tx.items...)
}

func (m *TranscriptModel) commitAssistant(tx *txn, at time.Time) bool {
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

func (m *TranscriptModel) beginTurn(at time.Time) {
	m.endTurn(types.StopReasonCancelled, at)
	m.turnStart = at
	m.Running = true
}

func (m *TranscriptModel) endTurn(stopReason types.StopReason, at time.Time) {
	m.endRound(at)

	if m.Running {
		var dur time.Duration
		if !m.turnStart.IsZero() && at.After(m.turnStart) {
			dur = at.Sub(m.turnStart)
		}
		m.committedEntries.commit(NewStatusEntry(m.nextEntryID(), stopReason, at, dur))
		m.Running = false
		m.turnStart = time.Time{}
	}
}

func (m *TranscriptModel) beginRound(at time.Time) {
	m.endRound(at)
}

func (m *TranscriptModel) endRound(at time.Time) {
	tx := m.tx()
	_ = m.commitAssistant(tx, at)

	m.activeRound.tools.cancel()
	toolEntries := m.activeRound.tools.Entries()
	if len(toolEntries) > 0 {
		tools := make([]Tool, 0, len(toolEntries))
		for _, e := range toolEntries {
			if t, ok := e.(Tool); ok {
				tools = append(tools, t)
			} else {
				slog.Warn("Found non-tool entry while committing end-of-round entries",
					"type", fmt.Sprintf("%T", e))
			}
		}

		if len(tools) > 0 {
			block := NewToolBlock(m.nextEntryID(), tools)
			tx.add(block)
		}
	}

	// The following is not an oversight: we do want to clear the active round state before
	// committing the transcript.
	m.activeRound.reset()
	m.commitTx(tx)
}

func (m *TranscriptModel) addSystemText(e events.SystemEvent) {
	m.endRound(e.At)
	m.committedEntries.commit(NewSystemEntry(m.nextEntryID(), e.Text, e.At))
}

func (m *TranscriptModel) addUserText(e events.UserTextEvent) {
	m.endRound(e.At)
	m.committedEntries.commit(NewUser(m.nextEntryID(), e.Text, e.At))
	m.Msgs.User++
}

func (m *TranscriptModel) addAssistantTextChunk(e events.AssistantChunkEvent) {
	if e.Meta != nil && e.Meta.Usage != nil {
		m.Usage.Add(e.Meta.Usage)
	}

	// Allow usage-only chunks with no text content so the UI can reflect token usage updates
	// that are not tied to visible assistant text (for example, tool-internal model calls).
	if e.Text == "" {
		m.activeRound.notify()
		return
	}

	// By definition, a round always begins when the first assistant response chunk is received
	if _, ok := m.activeRound.AssistantResponse(); !ok {
		m.beginRound(e.At)
	}

	m.activeRound.appendAssistantChunk(e.Text)
}

func (m *TranscriptModel) mutateTool(mut func(*txn)) {
	tx := m.tx()
	mut(tx)
	m.activeRound.notify()
	m.commitTx(tx)
}

func (m *TranscriptModel) addToolPending(e events.ToolAuthRequestEvent) {
	m.mutateTool(func(tx *txn) {
		_ = m.commitAssistant(tx, e.At)
		t := NewToolPending(m.nextEntryID(), e.CallID, e.Name, e.PermissionText)
		if m.activeRound.tools.add(t) {
			m.Msgs.Tools++
		}
	})
}

func (m *TranscriptModel) addToolStart(e events.ToolCallStartEvent) {
	m.mutateTool(func(tx *txn) {
		_ = m.commitAssistant(tx, e.At)
		t := NewToolRunning(m.nextEntryID(), e.CallID, e.Name, e.PermissionText, e.At)
		if m.activeRound.tools.start(t) {
			m.Msgs.Tools++
		}
	})
}

func (m *TranscriptModel) addToolEnded(e events.ToolResultEvent) {
	m.mutateTool(func(tx *txn) {
		_ = m.commitAssistant(tx, e.At)
		if !m.activeRound.tools.end(e.CallID, e.Summary, e.Output, e.Metrics, e.Format, e.DisplayMode, e.At) {
			slog.Warn("tool result received for unknown tool call ID", "call_id", e.CallID)
		}
	})
}

func (m *TranscriptModel) addError(e events.ErrorEvent) {
	summary := e.Summary
	if summary == "" {
		summary = "An unexpected error occurred."
	}
	entry := NewErrorEntry(
		m.nextEntryID(),
		e.At,
		e.Code,
		e.Source,
		summary,
		e.Detail,
		e.Context,
	)
	m.committedEntries.commit(entry)
}
