package transcript

import (
	"testing"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

func TestTranscriptModelUsageOnlyAssistantChunk(t *testing.T) {
	tm := NewTranscriptModel()

	// Begin a turn so that non-Always events (like AssistantChunkEvent)
	// are processed by the model.
	tm.Apply(events.NewTurnBegin())

	u := &types.TokenUsage{Input: 7, Output: 3, Cached: 1}
	tm.Apply(events.NewAssistantChunk("", u))

	got := tm.TokenUsage()
	if got.Input != 7 || got.Output != 3 || got.Cached != 1 {
		t.Fatalf("TokenUsage mismatch: got %+v, want %+v", got, *u)
	}

	// Usage-only chunks should not modify the live assistant response buffer.
	if text, ok := tm.Round().AssistantResponse(); ok || text != "" {
		t.Fatalf("expected no live assistant response for usage-only chunk; got %q, ok=%v", text, ok)
	}
}

func TestTranscriptModelAssistantChunkTextAndUsage(t *testing.T) {
	tm := NewTranscriptModel()
	tm.Apply(events.NewTurnBegin())

	// First chunk with usage.
	u1 := &types.TokenUsage{Input: 5, Output: 2, Cached: 1}
	tm.Apply(events.NewAssistantChunk("Hello", u1))

	// Second chunk with additional usage.
	u2 := &types.TokenUsage{Input: 3, Output: 1, Cached: 0}
	tm.Apply(events.NewAssistantChunk(" world", u2))

	got := tm.TokenUsage()
	if got.Input != 8 || got.Output != 3 || got.Cached != 1 {
		t.Fatalf("TokenUsage mismatch: got %+v, want Input=8 Output=3 Cached=1", got)
	}

	text, ok := tm.Round().AssistantResponse()
	if !ok {
		t.Fatalf("expected live assistant response to be available")
	}
	if text != "Hello world" {
		t.Fatalf("AssistantResponse=%q, want %q", text, "Hello world")
	}
}

func TestTranscriptModelAssistantCommittedOnTurnEnd(t *testing.T) {
	tm := NewTranscriptModel()

	tm.Apply(events.NewTurnBegin())
	tm.Apply(events.NewUserText("hi"))
	tm.Apply(events.NewAssistantChunk("hello", &types.TokenUsage{Input: 2, Output: 1}))

	before := tm.MessageCounters()
	if before.User != 1 || before.Assistant != 0 || before.Tools != 0 {
		t.Fatalf("MessageCounters before TurnEnd = %+v, want User=1 Assistant=0 Tools=0", before)
	}

	// Ending the turn should commit the assistant response and update counters.
	tm.Apply(events.NewTurnEnd(types.StopReasonEndTurn))

	after := tm.MessageCounters()
	if after.User != 1 || after.Assistant != 1 || after.Tools != 0 {
		t.Fatalf("MessageCounters after TurnEnd = %+v, want User=1 Assistant=1 Tools=0", after)
	}

	entries := tm.History().Entries()
	if len(entries) != 3 {
		t.Fatalf("expected 3 history entries (user, assistant, status), got %d", len(entries))
	}

	if entries[0].Kind() != KUser {
		t.Fatalf("entries[0].Kind=%v, want %v (user)", entries[0].Kind(), KUser)
	}
	if entries[1].Kind() != KAssistant {
		t.Fatalf("entries[1].Kind=%v, want %v (assistant)", entries[1].Kind(), KAssistant)
	}
	if entries[2].Kind() != KStatus {
		t.Fatalf("entries[2].Kind=%v, want %v (status)", entries[2].Kind(), KStatus)
	}

	asst, ok := entries[1].(Assistant)
	if !ok {
		t.Fatalf("entries[1] type=%T, want Assistant", entries[1])
	}
	if asst.Text != "hello" {
		t.Fatalf("assistant text=%q, want %q", asst.Text, "hello")
	}

	status, ok := entries[2].(StatusEntry)
	if !ok {
		t.Fatalf("entries[2] type=%T, want StatusEntry", entries[2])
	}
	if status.Duration <= 0 {
		t.Fatalf("expected positive duration on status entry; got %v", status.Duration)
	}

	if text, ok := tm.Round().AssistantResponse(); ok || text != "" {
		t.Fatalf("expected no live assistant response after TurnEnd; got %q, ok=%v", text, ok)
	}
}

func TestTranscriptModelAssistantChunkWithoutUsageDoesNotChangeUsage(t *testing.T) {
	tm := NewTranscriptModel()
	tm.Apply(events.NewTurnBegin())

	tm.Apply(events.NewAssistantChunk("hello", nil))

	got := tm.TokenUsage()
	if got != (types.TokenUsage{}) {
		t.Fatalf("expected zero TokenUsage when assistant chunk has no usage; got %+v", got)
	}
}

func TestTranscriptModelIgnoresAssistantChunkWhenNotRunning(t *testing.T) {
	tm := NewTranscriptModel()

	u := &types.TokenUsage{Input: 5, Output: 1, Cached: 0}
	tm.Apply(events.NewAssistantChunk("hello", u))

	// Without a preceding TurnBegin, AssistantChunkEvent should be ignored.
	if got := tm.TokenUsage(); got != (types.TokenUsage{}) {
		t.Fatalf("expected zero TokenUsage when not running; got %+v", got)
	}

	if len(tm.History().Entries()) != 0 {
		t.Fatalf("expected no history entries when not running")
	}

	if text, ok := tm.Round().AssistantResponse(); ok || text != "" {
		t.Fatalf("expected no live assistant response when not running; got %q, ok=%v", text, ok)
	}
}
