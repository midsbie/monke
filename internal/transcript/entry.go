package transcript

import (
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

type EntryID uint64

type Kind int

const (
	KUser Kind = iota + 1
	KAssistant
	KTool
	KToolBlock
	KStatus
	KSystem
	KError
)

type ToolState int

const (
	ToolPending ToolState = iota + 1
	ToolRunning
	ToolDone
	ToolCanceled
)

func (s ToolState) IsRunning() bool {
	return s == ToolPending || s == ToolRunning
}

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
		id             EntryID
		CorrID, Name   string
		State          ToolState
		PermissionText string
		Summary        string
		Output         string
		Metrics        map[string]int
		Format         types.ContentFormat
		DisplayMode    types.ToolDisplayMode
		StartAt        time.Time
		EndAt          time.Time
	}
	StatusEntry struct {
		id         EntryID
		StopReason types.StopReason
		At         time.Time
		Duration   time.Duration
	}
	SystemEntry struct {
		id   EntryID
		Text string
		At   time.Time
	}
	ErrorEntry struct {
		id EntryID

		At      time.Time
		Code    events.ErrorCode
		Source  events.ErrorSource
		Summary string
		Detail  string
		Context map[string]string
	}
	ToolBlock struct {
		id    EntryID
		tools []Tool
	}
)

func (e User) ID() EntryID { return e.id }
func (e User) Kind() Kind  { return KUser }

func (e Assistant) ID() EntryID { return e.id }
func (e Assistant) Kind() Kind  { return KAssistant }

func (e Tool) ID() EntryID              { return e.id }
func (e Tool) Kind() Kind               { return KTool }
func (e *Tool) Duration() time.Duration { return e.EndAt.Sub(e.StartAt) }

func (e ToolBlock) ID() EntryID { return e.id }
func (e ToolBlock) Kind() Kind  { return KToolBlock }

func (e StatusEntry) ID() EntryID { return e.id }
func (e StatusEntry) Kind() Kind  { return KStatus }

func (e SystemEntry) ID() EntryID { return e.id }
func (e SystemEntry) Kind() Kind  { return KSystem }

func (e ErrorEntry) ID() EntryID { return e.id }
func (e ErrorEntry) Kind() Kind  { return KError }

// Constructors to build immutable entry values from outside the package
func NewUser(id EntryID, text string, at time.Time) User {
	return User{id: id, Text: text, At: at}
}

func NewAssistant(id EntryID, text string, at time.Time) Assistant {
	return Assistant{id: id, Text: text, At: at}
}

func NewToolPending(id EntryID, corrID, name string, permissionText string) Tool {
	return Tool{id: id, CorrID: corrID, Name: name, State: ToolPending, PermissionText: permissionText}
}

func NewToolRunning(id EntryID, corrID, name string, permissionText string, startAt time.Time) Tool {
	return Tool{id: id, CorrID: corrID, Name: name, State: ToolRunning, PermissionText: permissionText, StartAt: startAt}
}

func NewToolBlock(id EntryID, tools []Tool) ToolBlock {
	copied := make([]Tool, len(tools))
	copy(copied, tools)
	return ToolBlock{id: id, tools: copied}
}

// NewStatusEntry constructs a status entry with a stop reason
func NewStatusEntry(id EntryID, stopReason types.StopReason, at time.Time, dur time.Duration) StatusEntry {
	return StatusEntry{id: id, StopReason: stopReason, At: at, Duration: dur}
}

func NewSystemEntry(id EntryID, text string, at time.Time) SystemEntry {
	return SystemEntry{id: id, Text: text, At: at}
}

func NewErrorEntry(id EntryID, at time.Time, code events.ErrorCode, source events.ErrorSource, summary, detail string, context map[string]string) ErrorEntry {
	ctx := make(map[string]string, len(context))
	for k, v := range context {
		ctx[k] = v
	}
	return ErrorEntry{
		id:      id,
		At:      at,
		Code:    code,
		Source:  source,
		Summary: summary,
		Detail:  detail,
		Context: ctx,
	}
}

func (e ToolBlock) Tools() []Tool {
	out := make([]Tool, len(e.tools))
	copy(out, e.tools)
	return out
}
