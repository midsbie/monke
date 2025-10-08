package agent

import (
	"context"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
)

type ToolInfo interface {
	Name() string
	HumanName() string
	IsInternal() bool
	IsSafe() bool
}

// Event is the interface for all stream events
type Event interface {
	event() // private marker method to seal the interface
}

// AssistantMessageEvent contains a full assistant turn from the model
type AssistantMessageEvent struct {
	At      time.Time
	Round   int
	Message *schema.Message
	Usage   modelclient.TokenUsage
}

func (AssistantMessageEvent) event() {}

// ToolCallStartEvent signals that a tool call is about to be executed
type ToolCallStartEvent struct {
	At      time.Time
	Round   int
	Tool    ToolInfo
	CallID  string
	Preview string
}

func (ToolCallStartEvent) event() {}

// ToolResultEvent contains the result of a tool execution
type ToolResultEvent struct {
	At       time.Time
	Round    int
	Tool     ToolInfo
	CallID   string
	Message  *schema.Message
	Duration time.Duration
	Summary  string
	Metrics  map[string]int
	Output   string
	// Success indicates whether the tool execution completed successfully
	Success bool
}

func (ToolResultEvent) event() {}

// UsageUpdateEvent provides cumulative token usage
type UsageUpdateEvent struct {
	At    time.Time
	Round int
	Usage modelclient.TokenUsage
}

func (UsageUpdateEvent) event() {}

// TerminatedEvent signals that the reasoning chain has ended
type TerminatedEvent struct {
	At     time.Time
	Round  int
	Status Status
	Usage  modelclient.TokenUsage
}

func (TerminatedEvent) event() {}

// ErrorEvent signals that an error occurred
type ErrorEvent struct {
	At    time.Time
	Round int
	Err   error
}

func (ErrorEvent) event() {}

// sendEvent returns true if the context is done (caller should abort), false otherwise
func sendEvent(ctx context.Context, ch chan<- Event, ev Event) bool {
	select {
	case ch <- ev:
		return false
	case <-ctx.Done():
		return true
	}
}

// ! Event constructors
// +--------------------------------------->
func evAssistantMessage(round int, msg *schema.Message, usage modelclient.TokenUsage) Event {
	return AssistantMessageEvent{
		At:      time.Now(),
		Round:   round,
		Message: msg,
		Usage:   usage,
	}
}

func evUsageUpdate(round int, usage modelclient.TokenUsage) Event {
	return UsageUpdateEvent{
		At:    time.Now(),
		Round: round,
		Usage: usage,
	}
}

func evTerminated(round int, usage modelclient.TokenUsage, status Status) Event {
	return TerminatedEvent{
		At:     time.Now(),
		Round:  round,
		Status: status,
		Usage:  usage,
	}
}

func evError(round int, err error) Event {
	return ErrorEvent{
		At:    time.Now(),
		Round: round,
		Err:   err,
	}
}

func evToolCallStart(round int, tool ToolInfo, callID, preview string) Event {
	return ToolCallStartEvent{
		At:      time.Now(),
		Round:   round,
		Tool:    tool,
		CallID:  callID,
		Preview: preview,
	}
}

func evToolResult(round int, tool ToolInfo, callID string, message *schema.Message, output string, dur time.Duration, summary string, metrics map[string]int, success bool) Event {
	return ToolResultEvent{
		At:       time.Now(),
		Round:    round,
		Tool:     tool,
		CallID:   callID,
		Message:  message,
		Output:   output,
		Duration: dur,
		Summary:  summary,
		Metrics:  metrics,
		Success:  success,
	}
}
