package agent

import (
	"context"
	"strings"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

// ChunkThrottler buffers and throttles chunk emissions at a fixed rate.
type ChunkThrottler struct {
	pub      EventPublisher
	interval time.Duration

	buffer   strings.Builder
	lastEmit time.Time
	usage    types.TokenUsage
}

// NewChunkThrottler creates a throttler that emits at most hz times per second.
func NewChunkThrottler(pub EventPublisher, hz int) *ChunkThrottler {
	return &ChunkThrottler{
		pub:      pub,
		interval: time.Second / time.Duration(hz),
	}
}

// Add buffers text and emits if the interval has elapsed.
// Returns false if emission was cancelled.
func (t *ChunkThrottler) Add(ctx context.Context, text string, usage types.TokenUsage) bool {
	if text != "" {
		t.buffer.WriteString(text)
	}

	t.usage.Add(&usage)

	if time.Since(t.lastEmit) < t.interval {
		return true
	}

	return t.emit(ctx)
}

// Flush emits any remaining buffered content.
// Returns false if emission was cancelled.
func (t *ChunkThrottler) Flush(ctx context.Context) bool {
	// Emit if there is either buffered text or accumulated usage.
	if t.buffer.Len() == 0 && t.usage.IsZero() {
		return true
	}

	return t.emit(ctx)
}

// Buffered returns the number of bytes currently buffered.
func (t *ChunkThrottler) Buffered() int {
	return t.buffer.Len()
}

func (t *ChunkThrottler) emit(ctx context.Context) bool {
	text := t.buffer.String()
	t.buffer.Reset()
	t.lastEmit = time.Now()

	// Snapshot and reset usage so each emitted chunk carries only the incremental usage since
	// the last emission. This keeps downstream token accounting accurate and avoids
	// double-counting.
	usage := t.usage
	t.usage = types.TokenUsage{}

	var usagePtr *types.TokenUsage
	if !usage.IsZero() {
		usagePtr = &usage
	}

	if t.pub == nil {
		return false
	}
	return t.pub.Publish(ctx, events.NewAssistantChunk(text, usagePtr))
}
