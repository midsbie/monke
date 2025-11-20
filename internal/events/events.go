package events

import (
	"errors"
	"log/slog"
	"time"

	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/utf8util"
)

// ErrBusClosed is returned when attempting to publish to a closed or nil bus.
var ErrBusClosed = errors.New("event bus is closed")

// Event is a protocol-neutral event interface used across the app.
type Event interface{ event() }

// AlwaysEvent marks events processed regardless of model state.
type AlwaysEvent interface{ always() } // marker method, no args

type TurnBeginEvent struct {
	At time.Time
}

// NewTurnBegin constructs a TurnBeginEvent using time.Now for the timestamp.
func NewTurnBegin() TurnBeginEvent {
	return TurnBeginEvent{At: time.Now()}
}

func (TurnBeginEvent) event()  {}
func (TurnBeginEvent) always() {}

type TurnEndEvent struct {
	At         time.Time
	StopReason types.StopReason
}

// NewTurnEnd constructs a TurnEndEvent using time.Now for the timestamp.
func NewTurnEnd(StopReason types.StopReason) TurnEndEvent {
	return TurnEndEvent{At: time.Now(), StopReason: StopReason}
}

func (TurnEndEvent) event() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e TurnEndEvent) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("stop_reason", e.StopReason.String()),
	)
}

// SystemEvent is a UI-facing informational message (non-error).
type SystemEvent struct {
	At   time.Time
	Text string
}

func (SystemEvent) event()  {}
func (SystemEvent) always() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e SystemEvent) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("text", utf8util.Ellipsis(e.Text, 100)),
	)
}

// NewSystem constructs a SystemEvent at the current time.
func NewSystem(text string) SystemEvent {
	return SystemEvent{At: time.Now(), Text: text}
}

// UserTextEvent represents a user-submitted text message.
type UserTextEvent struct {
	At   time.Time
	Text string
}

func (UserTextEvent) event()  {}
func (UserTextEvent) always() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e UserTextEvent) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("text", utf8util.Ellipsis(e.Text, 100)),
	)
}

// NewUserText constructs a UserTextEvent at the current time.
func NewUserText(text string) UserTextEvent {
	return UserTextEvent{At: time.Now(), Text: text}
}

// ErrorCode identifies the category of error for programmatic handling.
type ErrorCode string

const (
	// ErrorCodeUnknown indicates an unclassified error
	ErrorCodeUnknown ErrorCode = "unknown"
)

// ErrorEvent signals that an error occurred.
// Events carry structured error information (code, message, details)
// rather than concrete error interfaces. Concrete errors are logged
// internally before emission.
type ErrorEvent struct {
	At      time.Time
	Code    ErrorCode
	Message string
	Details map[string]string // Optional contextual key-value pairs
}

func (ErrorEvent) event()  {}
func (ErrorEvent) always() {}

// LogValue implements slog.LogValuer to provide concise log output.
func (e ErrorEvent) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("code", string(e.Code)),
		slog.String("message", e.Message),
	}
	if len(e.Details) > 0 {
		attrs = append(attrs, slog.Any("details", e.Details))
	}
	return slog.GroupValue(attrs...)
}

// NewError constructs an ErrorEvent.
func NewError(code ErrorCode, message string, details map[string]string) ErrorEvent {
	return ErrorEvent{
		At:      time.Now(),
		Code:    code,
		Message: message,
		Details: details,
	}
}

// BarrierEvent is a local-only synchronization event used to establish an
// ordering fence on the client event bus. It is not transported over ACP.
// Forwarders should acknowledge it by signaling Done, without forwarding to
// the transcript model or UI.
type BarrierEvent struct {
	Done chan struct{}
}

func (BarrierEvent) event()  {}
func (BarrierEvent) always() {}

// NewBarrier constructs a BarrierEvent with the provided channel. If done is
// nil, a new channel is created and returned to the caller via the struct.
func NewBarrier(done chan struct{}) BarrierEvent {
	if done == nil {
		done = make(chan struct{})
	}
	return BarrierEvent{Done: done}
}
