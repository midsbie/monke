package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

// ToolRunID identifies a tool run (correlation id from protocol)
type ToolRunID = string

type entryKind int

const (
	kindUser entryKind = iota + 1
	kindAssistant
	kindTool
	kindStatus
	kindSystem
	kindError
)

// Entry is a sealed interface implemented only in this package.
type Entry interface {
	kind() entryKind
}

// UserEntry represents a user message.
type UserEntry struct {
	Text string
	At   time.Time
}

func (UserEntry) kind() entryKind { return kindUser }

// AssistantEntry represents a fully materialized assistant message.
type AssistantEntry struct {
	Text string
	At   time.Time
}

func (AssistantEntry) kind() entryKind { return kindAssistant }

// ToolState represents lifecycle of a tool call.
type ToolState int

const (
	ToolPending ToolState = iota + 1
	ToolRunning
	ToolDone
)

// ToolCall expresses the full lifecycle of a tool call.
// A single ToolCall entry is inserted on StartTool and updated by UpdateTool/EndTool.
type ToolCall struct {
	CorrID  ToolRunID
	Name    string
	State   ToolState
	Preview string         // last status/preview (for pending/running)
	Summary string         // end summary
	Start   time.Time      // set on start
	End     time.Time      // set on end
	Ms      int64          // duration in ms (on end)
	Metrics map[string]int // optional metrics; primarily on end
	At      time.Time      // created/updated timestamp
}

func (ToolCall) kind() entryKind { return kindTool }

// StatusEntry displays transient status blocks.
type StatusEntry struct {
	Header string
	Status string
	Footer string
	At     time.Time
}

func (StatusEntry) kind() entryKind { return kindStatus }

// SystemEntry represents system messages (non-LLM messages).
type SystemEntry struct {
	Text string
	At   time.Time
}

func (SystemEntry) kind() entryKind { return kindSystem }

// ErrorEntry represents an error line.
type ErrorEntry struct {
	Err string
	At  time.Time
}

func (ErrorEntry) kind() entryKind { return kindError }

type Transcript struct {
	entries  []Entry
	openAsst *strings.Builder
	// Index of active tool calls by correlation id -> index in entries slice
	activeTools map[ToolRunID]int
	// cache:
	cachedRender string
	dirty        bool
}

func NewTranscript() *Transcript {
	return &Transcript{
		activeTools: make(map[ToolRunID]int),
		dirty:       true,
	}
}

func (t *Transcript) AddUser(text string) (string, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return "", errEmptyMessage
	}

	t.entries = append(t.entries, UserEntry{Text: s, At: time.Now()})
	t.dirty = true
	return s, nil
}

func (t *Transcript) AddAssistantChunk(text string) {
	if t.openAsst == nil {
		t.openAsst = &strings.Builder{}
	}

	s := strings.TrimSpace(text)
	if s == "" {
		return
	}

	t.openAsst.WriteString(s)
	t.openAsst.WriteString("\n")
	t.dirty = true
}

func (t *Transcript) CloseAssistant() {
	if t.openAsst == nil {
		return
	}

	if t.openAsst.Len() > 0 {
		t.entries = append(t.entries, AssistantEntry{Text: t.openAsst.String(), At: time.Now()})
	}

	t.openAsst = nil
	t.dirty = true
}

func (t *Transcript) AddError(err error) {
	if err == nil {
		return
	}

	t.entries = append(t.entries, ErrorEntry{Err: err.Error(), At: time.Now()})
	t.dirty = true
}

func (t *Transcript) AddStatus(header, status, footer string) {
	t.entries = append(t.entries, StatusEntry{
		Header: header, Status: status, Footer: footer, At: time.Now(),
	})
	t.dirty = true
}

func (t *Transcript) AddSystem(text string) {
	if text == "" {
		return
	}

	t.entries = append(t.entries, SystemEntry{Text: text, At: time.Now()})
	t.dirty = true
}

// StartTool appends a ToolCall and indexes it as active.
func (t *Transcript) StartTool(corrID, name, preview string) {
	now := time.Now()
	call := ToolCall{
		CorrID:  corrID,
		Name:    name,
		State:   ToolRunning,
		Preview: preview,
		Start:   now,
		At:      now,
	}

	idx := len(t.entries)
	t.entries = append(t.entries, call)
	t.activeTools[corrID] = idx
	t.dirty = true
}

// UpdateTool updates the ToolCall entry for the given correlation id.
func (t *Transcript) UpdateTool(corrID, preview string) {
	idx, ok := t.activeTools[corrID]
	if !ok || idx < 0 || idx >= len(t.entries) {
		return
	}

	now := time.Now()
	if tc, ok := t.entries[idx].(ToolCall); ok {
		if tc.State == 0 {
			tc.State = ToolRunning
		}
		tc.Preview = preview
		tc.At = now
		t.entries[idx] = tc
		t.dirty = true
	}
}

// EndTool completes a ToolCall and removes it from the active index.
func (t *Transcript) EndTool(corrID, name, summary string, metrics map[string]int) {
	now := time.Now()
	idx, ok := t.activeTools[corrID]
	if !ok || idx < 0 || idx >= len(t.entries) {
		// No StartTool; record finished call standalone
		tc := ToolCall{
			CorrID:  corrID,
			Name:    name,
			State:   ToolDone,
			Summary: summary,
			Start:   now,
			End:     now,
			Ms:      0,
			Metrics: metrics,
			At:      now,
		}
		t.entries = append(t.entries, tc)
		t.dirty = true
		return
	}

	if tc, ok := t.entries[idx].(ToolCall); ok {
		tc.Name = name
		tc.State = ToolDone
		tc.Summary = summary
		if tc.Start.IsZero() {
			tc.Start = now
		}
		tc.End = now
		tc.Ms = tc.End.Sub(tc.Start).Milliseconds()
		tc.Metrics = metrics
		tc.At = now
		t.entries[idx] = tc
		delete(t.activeTools, corrID)
		t.dirty = true
	}
}

// Render returns a memoized rendering of the transcript. It recomputes when dirty or
// when there are active tools.
func (t *Transcript) Render() string {
	if !t.dirty && len(t.activeTools) == 0 {
		return t.cachedRender
	}

	var b strings.Builder
	for _, e := range t.entries {
		switch v := e.(type) {
		case UserEntry:
			b.WriteString(v.Text)
			b.WriteString("\n")

		case AssistantEntry:
			b.WriteString(v.Text)
			if !strings.HasSuffix(v.Text, "\n") {
				b.WriteString("\n")
			}

		case ToolCall:
			switch v.State {
			case ToolPending, ToolRunning:
				line := "* " + v.Name
				if v.Preview != "" {
					line += ": " + v.Preview
				}
				b.WriteString(styleTool.Render(line))
				b.WriteString("\n")

			case ToolDone:
				line := fmt.Sprintf("• [%s] %s", v.Name, v.Summary)
				if v.Summary == "" {
					line = fmt.Sprintf("  [Tool ended: %s]", v.Name)
				}
				if v.Ms > 0 {
					line = fmt.Sprintf("%s (%dms)", line, v.Ms)
				}
				b.WriteString(styleTool.Render(line))
				b.WriteString("\n")
			}

		case StatusEntry:
			s := RenderVertical(v.Header, v.Status, v.Footer)
			b.WriteString(s)
			if !strings.HasSuffix(s, "\n") {
				b.WriteString("\n")
			}

		case SystemEntry:
			b.WriteString(v.Text)
			if !strings.HasSuffix(v.Text, "\n") {
				b.WriteString("\n")
			}

		case ErrorEntry:
			b.WriteString(styleError.Render("Error: "))
			b.WriteString(v.Err)
			b.WriteString("\n")

		default:
			log.Warn().Str("type", fmt.Sprintf("%T", v)).Msg("unknown transcript entry type")
		}
	}

	if t.openAsst != nil && t.openAsst.Len() > 0 {
		b.WriteString(t.openAsst.String())
	}

	t.cachedRender = b.String()
	t.dirty = false
	return t.cachedRender
}

// LineCount returns the number of lines in the current rendered view.
func (t *Transcript) LineCount() int {
	s := t.Render()
	if s == "" {
		return 0
	}

	return strings.Count(s, "\n") + 1
}
