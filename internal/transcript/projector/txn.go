package projector

import (
	"strings"
	"time"

	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/types"
	"github.com/rs/zerolog/log"
)

// Txn accumulates mutations and the resulting Delta
type Txn struct {
	p     *deltaProjector
	d     transcript.Delta
	dirty bool
}

func (tx *Txn) AddEntry(e transcript.Entry) {
	switch v := e.(type) {
	case transcript.User:
		ent := transcript.NewUser(tx.p.nextEntryID(), v.Text, v.At)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)
		tx.p.msgs.User++

	case transcript.Assistant:
		ent := transcript.NewAssistant(tx.p.nextEntryID(), v.Text, v.At)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)
		tx.p.msgs.Assistant++

	case transcript.SystemEntry:
		ent := transcript.NewSystemEntry(tx.p.nextEntryID(), v.Text, v.At)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)

	case transcript.ErrorEntry:
		ent := transcript.NewErrorEntry(tx.p.nextEntryID(), v.Msg, v.At)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)

	case transcript.StatusEntry:
		ent := transcript.NewStatusEntry(tx.p.nextEntryID(), v.StopReason, v.At)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)

	case transcript.Tool:
		log.Warn().Msg("Direct Tool entry insertion is not supported; use Tool* helpers")
		return

	default:
		log.Warn().Interface("entry", e).Msg("unknown entry type")
		return
	}

	tx.dirty = true
}

func (tx *Txn) BeginTurn(at time.Time) {
	if tx.p.inTurn {
		tx.EndTurn(at, types.StopReasonCancelled)
	}

	tx.mutate(func() {
		tx.cancelActiveTools(at)
		tx.p.inTurn = true
	})
}

func (tx *Txn) EndTurn(at time.Time, stopReason types.StopReason) {
	tx.OpenAssistantClose(at)

	tx.mutate(func() {
		tx.cancelActiveTools(at)

		ent := transcript.NewStatusEntry(tx.p.nextEntryID(), stopReason, at)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)

		tx.p.inTurn = false
	})
}

func (tx *Txn) OpenAssistantAppend(s string) {
	if s == "" {
		return
	}

	tx.mutate(func() {
		if tx.p.openAsst == nil {
			tx.p.openAsst = &strings.Builder{}
		}

		tx.p.openAsst.WriteString(s)
		tx.d.OpenAsstAppend += s
	})
}

func (tx *Txn) OpenAssistantClose(at time.Time) {
	if tx.p.openAsst == nil || tx.p.openAsst.Len() == 0 {
		tx.d.OpenAsstReset = true
		return
	}

	tx.mutate(func() {
		ent := transcript.NewAssistant(tx.p.nextEntryID(), tx.p.openAsst.String(), at)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)
		tx.p.openAsst = nil
		tx.d.OpenAsstReset = true
		tx.p.msgs.Assistant++
	})
}

func (tx *Txn) AddSystem(text string, at time.Time) {
	tx.mutate(func() {
		ent := transcript.NewSystemEntry(tx.p.nextEntryID(), text, at)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)
	})
}

func (tx *Txn) AddUser(text string, at time.Time) {
	tx.mutate(func() {
		ent := transcript.NewUser(tx.p.nextEntryID(), text, at)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)
		tx.p.msgs.User++
	})
}

func (tx *Txn) AddError(msg string, at time.Time) {
	tx.mutate(func() {
		ent := transcript.NewErrorEntry(tx.p.nextEntryID(), msg, at)
		tx.p.items = append(tx.p.items, ent)
		tx.d.Appended = append(tx.d.Appended, ent)
	})
}

func (tx *Txn) ToolAuthPending(callID, name, preview string, at time.Time) {
	tx.mutate(func() {
		ent := transcript.NewToolPending(tx.p.nextEntryID(), callID, name, preview, "", "", nil, at)
		idx := len(tx.p.items)
		tx.p.items = append(tx.p.items, ent)
		tx.p.activeTools[callID] = idx
		tx.d.Appended = append(tx.d.Appended, ent)
	})
}

func (tx *Txn) ToolStart(callID, name, preview string, at time.Time) {
	// If this call is already known, update it in-place without warning.
	if idx, ok := tx.p.activeTools[callID]; ok {
		log.Debug().Str("callID", callID).Msg("ToolStart on existing active tool; updating")

		tx.mutate(func() {
			if t, ok2 := tx.p.items[idx].(transcript.Tool); ok2 {
				t.State = transcript.ToolRunning
				t.Preview = preview
				t.Name = name
				t.StartAt = at
				t.EndAt = time.Time{}
				tx.updateTool(&tx.d, &t, idx)
			} else {
				log.Warn().Str("corrID", callID).Int("idx", idx).Msg("active tool index points to non-tool entry")
			}
		})
		return
	}

	// Otherwise, create a new active tool entry.
	tx.mutate(func() {
		ent := transcript.NewToolRunning(tx.p.nextEntryID(), callID, name, preview, "", "", nil, at)
		idx := len(tx.p.items)
		tx.p.items = append(tx.p.items, ent)
		tx.p.activeTools[callID] = idx
		tx.d.Appended = append(tx.d.Appended, ent)
	})
}

func (tx *Txn) ToolResult(callID, name, summary, output string, metrics map[string]int, at time.Time) {
	t, idx := tx.getActiveTool(callID)
	if t == nil {
		return
	}

	tx.mutate(func() {
		t.State = transcript.ToolDone
		t.Name = name
		t.Summary = summary
		t.Output = output
		t.Metrics = metrics
		t.EndAt = at
		tx.updateTool(&tx.d, t, idx)
		delete(tx.p.activeTools, callID)
		tx.p.msgs.Tools++
	})
}

// Usage/msgs coalescing
func (tx *Txn) SetUsage(u types.TokenUsage) {
	changed := tx.p.usage != u
	tx.p.usage = u
	uu := u
	tx.d.Usage = &uu
	if changed {
		tx.dirty = true
	}
}

func (tx *Txn) TouchMsgs() {
	m := tx.p.msgs
	tx.d.Msgs = &m
}

func (tx *Txn) getActiveTool(corrID string) (*transcript.Tool, int) {
	idx, ok := tx.p.activeTools[corrID]
	if !ok {
		log.Warn().Str("corrID", corrID).Msg("unknown correlation ID")
		return nil, -1
	} else if idx < 0 || idx >= len(tx.p.items) {
		log.Warn().
			Str("corrID", corrID).
			Int("len", len(tx.p.items)).
			Int("idx", idx).
			Msg("out-of-bounds index for tool")
		return nil, -1
	}

	t, ok := tx.p.items[idx].(transcript.Tool)
	if !ok {
		log.Warn().
			Str("corrID", corrID).
			Int("idx", idx).Msg("index points to non-tool entry")
		return nil, -1
	}

	return &t, idx
}

func (tx *Txn) updateTool(d *transcript.Delta, t *transcript.Tool, idx int) {
	tx.p.items[idx] = *t

	if d.Updated == nil {
		d.Updated = make(map[int]transcript.Entry)
	}
	d.Updated[idx] = *t
}

func (tx *Txn) mutate(fn func()) {
	fn()
	tx.dirty = true
}

// cancelActiveTools marks any active tool entries as done and removes them from the active
// set. Safe under projector mutex via Txn.
func (tx *Txn) cancelActiveTools(at time.Time) {
	if len(tx.p.activeTools) == 0 {
		return
	}

	for callID, idx := range tx.p.activeTools {
		if t, ok := tx.p.items[idx].(transcript.Tool); ok {
			if t.State.IsRunning() {
				t.State = transcript.ToolCanceled
				if t.Summary == "" {
					t.Summary = "Cancelled"
				}
				t.EndAt = at
				tx.updateTool(&tx.d, &t, idx)
			}
		}
		delete(tx.p.activeTools, callID)
	}
}

// anyToolRunning reports whether any active tool is in a running/pending state.
// Safe under Txn (projector mutex held).
func (tx *Txn) anyToolRunning() bool {
	for _, idx := range tx.p.activeTools {
		if t, ok := tx.p.items[idx].(transcript.Tool); ok && t.State.IsRunning() {
			return true
		}
	}
	return false
}
