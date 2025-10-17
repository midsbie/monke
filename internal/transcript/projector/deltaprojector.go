package projector

import (
	"strings"
	"sync"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/types"
	"github.com/rs/zerolog/log"
)

type Projector interface {
	// Executes fn atomically. All staged mutations are committed in one pass:
	// - internal state updated
	// - snapshot refreshed
	// - a single Delta published
	Update(fn func(tx *Txn))
	Apply(evs []events.Event)
	Reset()
	ReadModel() transcript.ReadModel
}

type deltaProjector struct {
	mu sync.Mutex
	rm *transcript.MemReadModel // we'll access via interface though
	// derived state
	items       []transcript.Entry
	epoch       uint32
	nextSeq     uint32
	openAsst    *strings.Builder
	activeTools map[string]int // corrID -> index in items
	busy        bool
	usage       types.TokenUsage
	msgs        types.MessageCounters
}

func NewSimple() Projector {
	p := &deltaProjector{
		rm:          transcript.NewMemReadModel(),
		activeTools: make(map[string]int),
	}
	p.commitSnapshot()
	return p
}

func (p *deltaProjector) ReadModel() transcript.ReadModel { return p.rm }

func (p *deltaProjector) Reset() {
	p.Update(func(tx *Txn) {
		p.items = nil
		// advance epoch to avoid ID reuse after reset
		p.epoch++
		p.nextSeq = 0
		p.openAsst = nil
		p.activeTools = make(map[string]int)
		p.busy = false
		p.usage = types.TokenUsage{}
		p.msgs = types.MessageCounters{}
	})
}

// Update executes fn atomically and publishes a single delta
func (p *deltaProjector) Update(fn func(tx *Txn)) {
	p.mu.Lock()

	tx := &Txn{p: p}
	prevUsage := p.usage
	prevMsgs := p.msgs
	prevBusy := p.busy
	committed := true

	// Execute mutation callback with panic safety
	if fn != nil {
		defer func() {
			if r := recover(); r != nil {
				log.Error().Interface("panic", r).Msg("projector Update panic; skipping delta publish")
				committed = false
			}
		}()
		fn(tx)
	}

	// Derive Busy and include header fields if changed
	p.busy = tx.anyToolRunning() || p.openAsst != nil
	busy := p.busy
	tx.d.Busy = &busy
	if !tx.dirty {
		tx.dirty = prevBusy != p.busy
	}

	if tx.d.Usage == nil && p.usage != prevUsage {
		u := p.usage
		tx.d.Usage = &u
		tx.dirty = true
	}
	if tx.d.Msgs == nil && p.msgs != prevMsgs {
		m := p.msgs
		tx.d.Msgs = &m
		tx.dirty = true
	}

	// If no effective change, skip publish
	if !tx.dirty {
		p.mu.Unlock()
		log.Trace().Msg("no changes in projector update; skipping delta publish")
		return
	}

	// Prepare snapshot and delta, then release lock for fanout
	snap := p.snapshotUnsafe()
	delta := tx.d
	p.mu.Unlock()

	if !committed {
		log.Trace().Msg("projector update not committed; skipping delta publish")
		return
	}

	p.rm.Set(snap)
	p.rm.Publish(delta)
	log.Trace().Msg("projector update committed and delta published")
}

// Apply maps canonical events to a single transactional update
func (p *deltaProjector) Apply(evs []events.Event) {
	if len(evs) == 0 {
		return
	}

	p.Update(func(tx *Txn) {
		for _, ev := range evs {
			switch e := ev.(type) {
			case events.SystemEvent:
				tx.AddSystem(e.Text, e.At)

			case events.UserTextEvent:
				tx.AddUser(e.Text, e.At)
				tx.TouchMsgs()

			case events.AssistantChunkEvent:
				if e.Text != "" {
					tx.OpenAssistantAppend(e.Text)
				}
				if e.Meta != nil && e.Meta.Usage != nil {
					tx.SetUsage(*e.Meta.Usage)
				}

			case events.AssistantDoneEvent:
				tx.OpenAssistantClose(func() time.Time {
					if e.At.IsZero() {
						return time.Now()
					}
					return e.At
				}())
				if e.Meta != nil && e.Meta.Usage != nil {
					tx.SetUsage(*e.Meta.Usage)
				}

			case events.ToolAuthRequestEvent:
				tx.ToolAuthPending(e.CallID, e.Name, e.Preview, e.At)

			case events.ToolCallStartEvent:
				tx.ToolStart(e.CallID, e.Name, e.Preview, e.At)

			case events.ToolResultEvent:
				ms := int64(0)
				if e.Duration > 0 {
					ms = e.Duration.Milliseconds()
				}
				tx.ToolResult(e.CallID, e.Name, e.Summary, e.Output, ms, e.Metrics, e.At)

			case events.UsageUpdateEvent:
				tx.SetUsage(e.Usage)

			case events.ErrorEvent:
				tx.AddError(func() string {
					if e.Message == "" {
						return "unknown error"
					}
					return e.Message
				}(), e.At)

			case events.TerminatedEvent:
				tx.AddStatus(e.StopReason, e.At)

			default:
				log.Warn().Interface("event", e).Msg("unhandled event type in projector apply")
			}
		}
	})
}

func (p *deltaProjector) commitSnapshot() {
	p.mu.Lock()
	s := p.snapshotUnsafe()
	p.mu.Unlock()
	p.rm.Set(s)
}

// snapshotUnsafe prepares and returns a snapshot under lock.
func (p *deltaProjector) snapshotUnsafe() transcript.Slice {
	s := transcript.Slice{
		Items: make([]transcript.Entry, len(p.items)),
		Seq:   0,
		Busy:  p.busy,
		OpenAssistant: func() string {
			if p.openAsst != nil {
				return p.openAsst.String()
			}
			return ""
		}(),
	}
	copy(s.Items, p.items)
	s.Usage = p.usage
	s.Msgs = p.msgs
	return s
}

// nextEntryID returns a process-unique EntryID under lock using an epoch+sequence scheme.
// Layout: high 32 bits = epoch, low 32 bits = sequence.
// This avoids ID reuse across Reset calls.
func (p *deltaProjector) nextEntryID() transcript.EntryID {
	id := (uint64(p.epoch) << 32) | uint64(p.nextSeq)
	p.nextSeq++
	return transcript.EntryID(id)
}
