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
	if t.buffer.Len() == 0 {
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
	return sendEvent(ctx, t.pub, events.NewAssistantChunk(text, &t.usage))
}
