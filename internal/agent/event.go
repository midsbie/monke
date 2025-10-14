package agent

import (
	"context"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

// sendEvent returns true if the context is done (caller should abort), false otherwise
func sendEvent(ctx context.Context, ch chan<- events.Event, ev events.Event) bool {
	select {
	case ch <- ev:
		return false
	case <-ctx.Done():
		return true
	}
}

// ! Event constructors (protocol-neutral)
// +--------------------------------------->
func evAssistantChunk(round int, text string) events.Event {
	return events.AssistantChunkEvent{At: time.Now(), Round: round, Text: text}
}

func evAssistantDone(round int, usage types.TokenUsage) events.Event {
	meta := &events.AssistantMeta{Usage: &usage}
	return events.AssistantDoneEvent{At: time.Now(), Round: round, Meta: meta}
}

func evUsageUpdate(round int, usage types.TokenUsage) events.Event {
	return events.UsageUpdateEvent{At: time.Now(), Round: round, Usage: usage}
}

func evTerminated(round int, status types.StopReason) events.Event {
	return events.TerminatedEvent{At: time.Now(), Round: round, StopReason: status}
}

func evError(round int, code events.ErrorCode, message string, details map[string]string) events.Event {
	return events.ErrorEvent{
		At:      time.Now(),
		Round:   round,
		Code:    code,
		Message: message,
		Details: details,
	}
}

func evToolCallStart(round int, callID, name, preview string) events.Event {
	return events.ToolCallStartEvent{At: time.Now(), Round: round, CallID: callID, Name: name, Preview: preview}
}

func evToolResult(round int, callID, name string, output string, dur time.Duration, summary string, metrics map[string]int, success bool) events.Event {
	return events.ToolResultEvent{At: time.Now(), Round: round, CallID: callID, Name: name, Output: output, Duration: dur, Summary: summary, Metrics: metrics, Success: success}
}
