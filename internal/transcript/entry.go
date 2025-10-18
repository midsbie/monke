package transcript

import (
	"time"

	"github.com/midsbie/monke/internal/types"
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
		id           EntryID
		CorrID, Name string
		State        ToolState
		Preview      string
		Summary      string
		Output       string
		Metrics      map[string]int
		StartAt      time.Time
		EndAt        time.Time
	}
	StatusEntry struct {
		id         EntryID
		StopReason types.StopReason
		At         time.Time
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

func (e User) ID() EntryID { return e.id }
func (e User) Kind() Kind  { return KUser }

func (e Assistant) ID() EntryID { return e.id }
func (e Assistant) Kind() Kind  { return KAssistant }

func (e Tool) ID() EntryID              { return e.id }
func (e Tool) Kind() Kind               { return KTool }
func (e *Tool) Duration() time.Duration { return e.EndAt.Sub(e.StartAt) }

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

func NewToolPending(id EntryID, corrID, name string, preview, summary, output string, metrics map[string]int, at time.Time) Tool {
	return Tool{id: id, CorrID: corrID, Name: name, State: ToolPending, Preview: preview, Summary: summary, Output: output, Metrics: metrics, StartAt: at}
}

func NewToolRunning(id EntryID, corrID, name string, preview, summary, output string, metrics map[string]int, at time.Time) Tool {
	return Tool{id: id, CorrID: corrID, Name: name, State: ToolRunning, Preview: preview, Summary: summary, Output: output, Metrics: metrics, StartAt: at}
}

// NewStatusEntry constructs a status entry with a stop reason
func NewStatusEntry(id EntryID, stopReason types.StopReason, at time.Time) StatusEntry {
	return StatusEntry{id: id, StopReason: stopReason, At: at}
}

func NewSystemEntry(id EntryID, text string, at time.Time) SystemEntry {
	return SystemEntry{id: id, Text: text, At: at}
}

func NewErrorEntry(id EntryID, msg string, at time.Time) ErrorEntry {
	return ErrorEntry{id: id, Msg: msg, At: at}
}
