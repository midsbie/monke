package transcript

import "time"

// Seq is a monotonically increasing sequence id for events
type Seq uint64

// Event is a typed transcript event with a timestamp
type Event interface{ Time() time.Time }

// Concrete events
type (
	UserText struct {
		At   time.Time
		Text string
	}
	AssistantDelta struct {
		At   time.Time
		Text string
	}
	AssistantDone struct{ At time.Time }
	ToolStart     struct {
		At                    time.Time
		CorrID, Name, Preview string
	}
	ToolUpdate struct {
		At              time.Time
		CorrID, Preview string
	}
	ToolEnd struct {
		At                    time.Time
		CorrID, Name, Summary string
		Ms                    int64
		Metrics               map[string]int
	}
	Usage struct {
		At              time.Time
		In, Out, Cached int
	}
	System struct {
		At   time.Time
		Text string
	}
	Status struct {
		At                     time.Time
		Header, Status, Footer string
	}
	Error struct {
		At  time.Time
		Msg string
	}
	Terminated struct {
		At     time.Time
		Status string
	}
)

func (e UserText) Time() time.Time       { return e.At }
func (e AssistantDelta) Time() time.Time { return e.At }
func (e AssistantDone) Time() time.Time  { return e.At }
func (e ToolStart) Time() time.Time      { return e.At }
func (e ToolUpdate) Time() time.Time     { return e.At }
func (e ToolEnd) Time() time.Time        { return e.At }
func (e Usage) Time() time.Time          { return e.At }
func (e System) Time() time.Time         { return e.At }
func (e Status) Time() time.Time         { return e.At }
func (e Error) Time() time.Time          { return e.At }
func (e Terminated) Time() time.Time     { return e.At }
