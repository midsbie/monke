package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// ToolRunID identifies a tool run (correlation id from protocol)
type ToolRunID = string

type entryKind int

const (
	kindUser entryKind = iota + 1
	kindAssistant
	kindTool
	kindStatus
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

// ToolEventKind represents lifecycle phase of a tool run.
type ToolEventKind int

const (
	ToolStart ToolEventKind = iota + 1
	ToolProgress
	ToolEnd
)

// ToolEvent is a first-class transcript entry for tool lifecycle.
type ToolEvent struct {
	CorrID  ToolRunID
	Name    string
	Kind    ToolEventKind
	Preview string         // for Start/Progress
	Summary string         // for End
	Start   time.Time      // set on Start
	End     time.Time      // set on End
	Ms      int64          // filled on End
	Metrics map[string]int // optional metrics; primarily on End
	At      time.Time      // event timestamp
}

func (ToolEvent) kind() entryKind { return kindTool }

// StatusEntry displays transient status blocks.
type StatusEntry struct {
	Header string
	Status string
	Footer string
	At     time.Time
}

func (StatusEntry) kind() entryKind { return kindStatus }

// ErrorEntry represents an error line.
type ErrorEntry struct {
	Err string
	At  time.Time
}

func (ErrorEntry) kind() entryKind { return kindError }

type Transcript struct {
	entries     []Entry
	openAsst    *strings.Builder
	activeTools map[ToolRunID]*ToolEvent // last Start/Progress event for each active run; Start holds Start time
	// cache:
	cachedRender string
	dirty        bool
}

func NewTranscript() *Transcript {
	return &Transcript{
		activeTools: make(map[ToolRunID]*ToolEvent),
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

// StartTool appends a ToolStart event and indexes it as active.
func (t *Transcript) StartTool(corrID, name, preview string) {
	now := time.Now()
	ev := &ToolEvent{
		CorrID:  corrID,
		Name:    name,
		Kind:    ToolStart,
		Preview: preview,
		Start:   now,
		At:      now,
	}

	t.entries = append(t.entries, *ev)
	t.activeTools[corrID] = ev
	t.dirty = true
}

// UpdateTool appends a ToolProgress event and updates the active index.
func (t *Transcript) UpdateTool(corrID, preview string) {
	active := t.activeTools[corrID]
	if active == nil {
		return
	}

	now := time.Now()
	ev := &ToolEvent{
		CorrID:  corrID,
		Name:    active.Name,
		Kind:    ToolProgress,
		Preview: preview,
		Start:   active.Start, // carry forward start time for convenience
		At:      now,
	}

	t.entries = append(t.entries, *ev)
	// keep latest preview in index for rendering
	t.activeTools[corrID] = ev
	t.dirty = true
}

// EndTool appends a ToolEnd event and removes the run from the active index.
func (t *Transcript) EndTool(corrID, name, summary string, metrics map[string]int) {
	start := t.activeTools[corrID]
	now := time.Now()

	ev := ToolEvent{
		CorrID:  corrID,
		Name:    name,
		Kind:    ToolEnd,
		Summary: summary,
		Start:   zeroOr(start, now).Start,
		End:     now,
		At:      now,
		Metrics: metrics,
	}

	if ev.Start.IsZero() {
		ev.Ms = 0
	} else {
		ev.Ms = ev.End.Sub(ev.Start).Milliseconds()
	}

	delete(t.activeTools, corrID)
	t.entries = append(t.entries, ev)
	t.dirty = true
}

// ActiveTools returns snapshots of current active tool starts/progresses.
func (t *Transcript) ActiveTools() []*ToolEvent {
	if len(t.activeTools) == 0 {
		return nil
	}

	out := make([]*ToolEvent, 0, len(t.activeTools))
	for _, v := range t.activeTools {
		out = append(out, v)
	}

	return out
}

func zeroOr(ev *ToolEvent, fallback time.Time) *ToolEvent {
	if ev != nil {
		return ev
	}

	return &ToolEvent{Start: fallback}
}

var spinFrames = []rune{'⠇', '⠋', '⠙', '⠸', '⠴', '⠦'}

func spinnerFrame(tick int) rune {
	n := len(spinFrames)
	if n == 0 {
		return '⠇'
	}
	if tick < 0 {
		tick = -tick
	}
	return spinFrames[tick%n]
}

// Render returns a memoized rendering of the transcript. It recomputes when dirty or
// when there are active tools (to animate spinners).
func (t *Transcript) Render(tick int) string {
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

		case ToolEvent:
			switch v.Kind {
			case ToolStart, ToolProgress:
				lead := "•"
				if _, ok := t.activeTools[v.CorrID]; ok {
					lead = string(spinnerFrame(tick))
				}

				line := fmt.Sprintf("%s %s", lead, v.Name)
				if v.Preview != "" {
					line = fmt.Sprintf("%s: %s", line, v.Preview)
				}

				b.WriteString(styleTool.Render(line))
				b.WriteString("\n")

			case ToolEnd:
				line := fmt.Sprintf("  [%s] %s", v.Name, v.Summary)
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
			s := lipgloss.JoinVertical(lipgloss.Left, v.Header, v.Status, v.Footer)
			b.WriteString(s)
			if !strings.HasSuffix(s, "\n") {
				b.WriteString("\n")
			}

		case ErrorEntry:
			b.WriteString(styleError.Render("Error: "))
			b.WriteString(v.Err)
			b.WriteString("\n")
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
func (t *Transcript) LineCount(tick int) int {
	s := t.Render(tick)
	if s == "" {
		return 0
	}

	return strings.Count(s, "\n") + 1
}
