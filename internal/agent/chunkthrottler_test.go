package agent

import (
	"context"
	"testing"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

type recordingPublisher struct {
	events []events.Event
}

func (p *recordingPublisher) Publish(_ context.Context, ev events.Event) bool {
	p.events = append(p.events, ev)
	return true
}

type failingPublisher struct {
	calls int
}

func (p *failingPublisher) Publish(_ context.Context, _ events.Event) bool {
	p.calls++
	return false
}

func TestChunkThrottlerFlushNoopWhenEmpty(t *testing.T) {
	ctx := context.Background()
	pub := &recordingPublisher{}
	th := NewChunkThrottler(pub, 10)

	if ok := th.Flush(ctx); !ok {
		t.Fatalf("Flush returned false on empty throttler")
	}
	if len(pub.events) != 0 {
		t.Fatalf("expected 0 events, got %d", len(pub.events))
	}
}

func TestChunkThrottlerEmitsUsageOnlyOnFlush(t *testing.T) {
	ctx := context.Background()
	pub := &recordingPublisher{}
	th := NewChunkThrottler(pub, 10)

	// Prevent immediate emission from Add; accumulate usage only.
	th.lastEmit = time.Now()
	if ok := th.Add(ctx, "", types.TokenUsage{Input: 10}); !ok {
		t.Fatalf("Add returned false")
	}

	if len(pub.events) != 0 {
		t.Fatalf("expected 0 events before Flush, got %d", len(pub.events))
	}

	if ok := th.Flush(ctx); !ok {
		t.Fatalf("Flush returned false")
	}

	if len(pub.events) != 1 {
		t.Fatalf("expected 1 event after Flush, got %d", len(pub.events))
	}

	ev, ok := pub.events[0].(events.AssistantChunkEvent)
	if !ok {
		t.Fatalf("expected AssistantChunkEvent, got %T", pub.events[0])
	}
	if ev.Text != "" {
		t.Fatalf("expected empty text for usage-only chunk, got %q", ev.Text)
	}
	if ev.Meta == nil || ev.Meta.Usage == nil {
		t.Fatalf("expected usage metadata on usage-only chunk")
	}
	if got := ev.Meta.Usage.Input; got != 10 {
		t.Fatalf("usage.Input=%d, want 10", got)
	}
	if !th.usage.IsZero() {
		t.Fatalf("expected throttler usage to be reset after emit; got %+v", th.usage)
	}
	if th.Buffered() != 0 {
		t.Fatalf("expected buffer to be reset after emit; got %d", th.Buffered())
	}
}

func TestChunkThrottlerEmitsTextOnlyWhenUsageZero(t *testing.T) {
	ctx := context.Background()
	pub := &recordingPublisher{}
	th := NewChunkThrottler(pub, 10)

	// Force immediate emission on Add by making lastEmit very old.
	th.lastEmit = time.Time{}
	if ok := th.Add(ctx, "hello", types.TokenUsage{}); !ok {
		t.Fatalf("Add returned false")
	}

	if len(pub.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(pub.events))
	}

	ev, ok := pub.events[0].(events.AssistantChunkEvent)
	if !ok {
		t.Fatalf("expected AssistantChunkEvent, got %T", pub.events[0])
	}
	if ev.Text != "hello" {
		t.Fatalf("text=%q, want %q", ev.Text, "hello")
	}
	if ev.Meta != nil && ev.Meta.Usage != nil {
		t.Fatalf("expected no usage metadata when usage is zero; got %+v", ev.Meta.Usage)
	}

	// Flush should not emit any additional events when there is nothing buffered.
	if ok := th.Flush(ctx); !ok {
		t.Fatalf("Flush returned false")
	}
	if len(pub.events) != 1 {
		t.Fatalf("expected still 1 event after Flush, got %d", len(pub.events))
	}
}

func TestChunkThrottlerAggregatesTextAndUsageAcrossAdds(t *testing.T) {
	ctx := context.Background()
	pub := &recordingPublisher{}
	th := NewChunkThrottler(pub, 10)

	// Make lastEmit recent so both Adds only buffer and accumulate usage.
	th.lastEmit = time.Now()

	if ok := th.Add(ctx, "Hel", types.TokenUsage{Input: 3}); !ok {
		t.Fatalf("first Add returned false")
	}
	if ok := th.Add(ctx, "lo", types.TokenUsage{Input: 5}); !ok {
		t.Fatalf("second Add returned false")
	}

	if len(pub.events) != 0 {
		t.Fatalf("expected 0 events before Flush, got %d", len(pub.events))
	}
	if th.Buffered() == 0 {
		t.Fatalf("expected buffered text before Flush")
	}

	if ok := th.Flush(ctx); !ok {
		t.Fatalf("Flush returned false")
	}

	if len(pub.events) != 1 {
		t.Fatalf("expected 1 event after Flush, got %d", len(pub.events))
	}

	ev, ok := pub.events[0].(events.AssistantChunkEvent)
	if !ok {
		t.Fatalf("expected AssistantChunkEvent, got %T", pub.events[0])
	}
	if ev.Text != "Hello" {
		t.Fatalf("text=%q, want %q", ev.Text, "Hello")
	}
	if ev.Meta == nil || ev.Meta.Usage == nil {
		t.Fatalf("expected usage metadata on aggregated emit")
	}
	if got := ev.Meta.Usage.Input; got != 8 {
		t.Fatalf("usage.Input=%d, want 8", got)
	}
}

func TestChunkThrottlerEmitsIncrementalUsage(t *testing.T) {
	ctx := context.Background()
	pub := &recordingPublisher{}
	th := NewChunkThrottler(pub, 10)

	// First emission: usage of 10 input tokens.
	th.lastEmit = time.Time{}
	if ok := th.Add(ctx, "hello", types.TokenUsage{Input: 10}); !ok {
		t.Fatalf("Add returned false")
	}

	if len(pub.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(pub.events))
	}

	first, ok := pub.events[0].(events.AssistantChunkEvent)
	if !ok {
		t.Fatalf("expected AssistantChunkEvent, got %T", pub.events[0])
	}
	if first.Meta == nil || first.Meta.Usage == nil {
		t.Fatalf("expected first chunk to carry usage")
	}
	if got := first.Meta.Usage.Input; got != 10 {
		t.Fatalf("first chunk usage.Input=%d, want 10", got)
	}
	if !th.usage.IsZero() {
		t.Fatalf("expected internal usage to be reset after emit; got %+v", th.usage)
	}

	// Second emission: ensure usage is incremental (5), not cumulative (15).
	th.lastEmit = time.Time{}
	if ok := th.Add(ctx, "world", types.TokenUsage{Input: 5}); !ok {
		t.Fatalf("Add returned false")
	}

	if len(pub.events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(pub.events))
	}

	second, ok := pub.events[1].(events.AssistantChunkEvent)
	if !ok {
		t.Fatalf("expected AssistantChunkEvent, got %T", pub.events[1])
	}
	if second.Meta == nil || second.Meta.Usage == nil {
		t.Fatalf("expected second chunk to carry usage")
	}
	if got := second.Meta.Usage.Input; got != 5 {
		t.Fatalf("second chunk usage.Input=%d, want 5", got)
	}
	if !th.usage.IsZero() {
		t.Fatalf("expected internal usage to be reset after second emit; got %+v", th.usage)
	}
}

func TestChunkThrottlerRespectsInterval(t *testing.T) {
	ctx := context.Background()
	pub := &recordingPublisher{}
	th := NewChunkThrottler(pub, 10)

	// Set lastEmit to now so the first Add only buffers and does not emit.
	th.lastEmit = time.Now()
	if ok := th.Add(ctx, "one", types.TokenUsage{Input: 1}); !ok {
		t.Fatalf("Add returned false")
	}
	if len(pub.events) != 0 {
		t.Fatalf("expected 0 events after first Add, got %d", len(pub.events))
	}

	// Make lastEmit sufficiently old so the next Add triggers an emit.
	th.lastEmit = time.Now().Add(-2 * th.interval)
	if ok := th.Add(ctx, "two", types.TokenUsage{Input: 1}); !ok {
		t.Fatalf("Add returned false on second call")
	}

	if len(pub.events) != 1 {
		t.Fatalf("expected 1 event after second Add, got %d", len(pub.events))
	}

	ev, ok := pub.events[0].(events.AssistantChunkEvent)
	if !ok {
		t.Fatalf("expected AssistantChunkEvent, got %T", pub.events[0])
	}
	if ev.Text != "onetwo" {
		t.Fatalf("text=%q, want %q", ev.Text, "onetwo")
	}
	if ev.Meta == nil || ev.Meta.Usage == nil || ev.Meta.Usage.Input != 2 {
		t.Fatalf("expected aggregated usage.Input=2, got %+v", ev.Meta)
	}
}

func TestChunkThrottlerAddAndFlushReturnFalseOnPublishFailure(t *testing.T) {
	ctx := context.Background()
	failPub := &failingPublisher{}

	// Add path: immediate emit fails.
	th1 := NewChunkThrottler(failPub, 10)
	th1.lastEmit = time.Time{}
	if ok := th1.Add(ctx, "hello", types.TokenUsage{Input: 1}); ok {
		t.Fatalf("expected Add to return false when publish fails")
	}
	if failPub.calls != 1 {
		t.Fatalf("expected 1 publish call, got %d", failPub.calls)
	}

	// Flush path: buffered emit fails.
	failPub2 := &failingPublisher{}
	th2 := NewChunkThrottler(failPub2, 10)
	th2.lastEmit = time.Now()
	if ok := th2.Add(ctx, "world", types.TokenUsage{Input: 1}); !ok {
		t.Fatalf("Add returned false unexpectedly")
	}
	if ok := th2.Flush(ctx); ok {
		t.Fatalf("expected Flush to return false when publish fails")
	}
	if failPub2.calls != 1 {
		t.Fatalf("expected 1 publish call, got %d", failPub2.calls)
	}
}

func TestChunkThrottlerBufferedTracksTextLength(t *testing.T) {
	ctx := context.Background()
	pub := &recordingPublisher{}
	th := NewChunkThrottler(pub, 10)

	th.lastEmit = time.Now()
	if ok := th.Add(ctx, "abc", types.TokenUsage{}); !ok {
		t.Fatalf("Add returned false")
	}
	if th.Buffered() != len("abc") {
		t.Fatalf("Buffered=%d, want %d", th.Buffered(), len("abc"))
	}

	if ok := th.Add(ctx, "def", types.TokenUsage{}); !ok {
		t.Fatalf("Add returned false")
	}
	if th.Buffered() != len("abcdef") {
		t.Fatalf("Buffered=%d, want %d", th.Buffered(), len("abcdef"))
	}

	if ok := th.Flush(ctx); !ok {
		t.Fatalf("Flush returned false")
	}
	if th.Buffered() != 0 {
		t.Fatalf("expected buffer to be reset after Flush; got %d", th.Buffered())
	}
	if len(pub.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(pub.events))
	}
}
