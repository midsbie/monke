package projector

import (
	"strings"
	"sync"

	"github.com/midsbie/monke/internal/transcript"
)

type Projector interface {
	Apply(evs []transcript.Event)
	Reset()
	ReadModel() transcript.ReadModel
}

type simpleProjector struct {
	mu sync.Mutex
	rm *transcript.MemReadModel // we'll access via interface though
	// derived state
	items       []transcript.Entry
	nextID      transcript.EntryID
	openAsst    *strings.Builder
	activeTools map[string]int // corrID -> index in items
	busy        bool
	usage       struct{ In, Out, Cached int }
	msgs        struct{ User, Asst, Tool int }
}

func NewSimple() Projector {
	return &simpleProjector{
		rm:          transcript.NewMemReadModel(),
		activeTools: make(map[string]int),
	}
}

func (p *simpleProjector) ReadModel() transcript.ReadModel { return p.rm }

func (p *simpleProjector) Reset() {
	p.mu.Lock()
	p.items = nil
	p.nextID = 0
	p.openAsst = nil
	p.activeTools = make(map[string]int)
	p.busy = false
	p.usage = struct{ In, Out, Cached int }{}
	p.msgs = struct{ User, Asst, Tool int }{}
	p.mu.Unlock()
	p.publish()
}

func (p *simpleProjector) Apply(evs []transcript.Event) {
	if len(evs) == 0 {
		return
	}

	p.mu.Lock()
	for _, ev := range evs {
		switch e := ev.(type) {
		case transcript.UserText:
			p.items = append(p.items, transcript.NewUser(p.nextID, e.Text, e.At))
			p.nextID++
			p.msgs.User++
			p.busy = true

		case transcript.AssistantDelta:
			if p.openAsst == nil {
				p.openAsst = &strings.Builder{}
			}
			s := strings.TrimSpace(e.Text)
			if s != "" {
				p.openAsst.WriteString(s)
				p.openAsst.WriteString("\n")
			}
			p.busy = true

		case transcript.AssistantDone:
			if p.openAsst != nil && p.openAsst.Len() > 0 {
				p.items = append(p.items, transcript.NewAssistant(p.nextID, p.openAsst.String(), e.At))
				p.nextID++
				p.msgs.Asst++
			}
			p.openAsst = nil
			// busy only if tools running
			p.busy = p.anyToolRunning()

		case transcript.ToolStart:
			now := e.At
			entry := transcript.NewTool(p.nextID, e.CorrID, e.Name, transcript.ToolRunning, e.Preview, "", 0, nil, now)
			p.items = append(p.items, entry)
			p.activeTools[e.CorrID] = len(p.items) - 1
			p.nextID++
			p.msgs.Tool++
			p.busy = true

		case transcript.ToolUpdate:
			if idx, ok := p.activeTools[e.CorrID]; ok && idx >= 0 && idx < len(p.items) {
				if t, ok2 := p.items[idx].(transcript.Tool); ok2 {
					t.State = transcript.ToolRunning
					t.Preview = e.Preview
					p.items[idx] = t
					p.busy = true
				}
			}

		case transcript.ToolEnd:
			if idx, ok := p.activeTools[e.CorrID]; ok && idx >= 0 && idx < len(p.items) {
				if t, ok2 := p.items[idx].(transcript.Tool); ok2 {
					t.State = transcript.ToolDone
					t.Name = e.Name
					t.Summary = e.Summary
					if t.Ms == 0 && e.Ms == 0 {
						t.Ms = 0
					} else {
						t.Ms = e.Ms
					}
					t.Metrics = e.Metrics
					t.At = e.At
					p.items[idx] = t
					delete(p.activeTools, e.CorrID)
				}
			} else {
				// no start seen; append a standalone done entry
				p.items = append(p.items, transcript.NewTool(p.nextID, e.CorrID, e.Name, transcript.ToolDone, "", e.Summary, e.Ms, e.Metrics, e.At))
				p.nextID++
				p.msgs.Tool++
			}
			p.busy = p.anyToolRunning() || p.openAsst != nil

		case transcript.Usage:
			p.usage.In = e.In
			p.usage.Out = e.Out
			p.usage.Cached = e.Cached

		case transcript.System:
			p.items = append(p.items, transcript.NewSystemEntry(p.nextID, e.Text, e.At))
			p.nextID++

		case transcript.Status:
			p.items = append(p.items, transcript.NewStatusEntry(p.nextID, e.Header, e.Status, e.Footer, e.At))
			p.nextID++

		case transcript.Error:
			p.items = append(p.items, transcript.NewErrorEntry(p.nextID, e.Msg, e.At))
			p.nextID++
			// on error, stop busy unless tools running
			p.busy = p.anyToolRunning() || p.openAsst != nil

		case transcript.Terminated:
			msg := "\n[Done]\n"
			if e.Status == "max_rounds_exceeded" {
				msg = "\n[Agent stopped: max tool rounds exceeded]\n"
			}
			p.items = append(p.items, transcript.NewStatusEntry(p.nextID, "", msg, "", e.At))
			p.nextID++
			p.busy = false
		}
	}
	p.mu.Unlock()
	p.publish()
}

func (p *simpleProjector) anyToolRunning() bool {
	for _, idx := range p.activeTools {
		if t, ok := p.items[idx].(transcript.Tool); ok && (t.State == transcript.ToolPending || t.State == transcript.ToolRunning) {
			return true
		}
	}
	return false
}

func (p *simpleProjector) publish() {
	p.mu.Lock()
	s := transcript.Slice{
		Items: make([]transcript.Entry, len(p.items)),
		Seq:   0, // seq not tracked for now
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
	p.mu.Unlock()
	// publish snapshot to read model
	p.rm.Publish(s)
}
