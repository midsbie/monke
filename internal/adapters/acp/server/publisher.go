package acp

import (
	"context"
	"sync"

	appagent "github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/events"
)

// publisherFactory implements appagent.EventOutFactory for ACP.
type publisherFactory struct{}

func (f *publisherFactory) New(ctx context.Context) appagent.EventOut {
	p := &eventPublisher{out: make(chan events.Event, 16)}

	go func() {
		<-ctx.Done()

		p.mu.Lock()
		p.closing = true
		p.mu.Unlock()

		// Wait for in-flight publishes to finish before closing.
		p.wg.Wait()
		close(p.out)
	}()

	return p
}

// eventPublisher coordinates closing of the outbound event channel with in-flight
// Publish calls.
//
// Important subtlety:
//   - The context passed to New(ctx) is the turn / session lifetime used to decide
//     when the Events() stream should end.
//   - The context passed to Publish(ctx, ev) comes from the agent layer
//     (turnRunner, ChunkThrottler, etc.) and is not guaranteed to be the same
//     context value as the one used in New.
//
// An earlier, simpler implementation closed p.out as soon as the New(ctx) context
// was done and relied on the Publish(ctx, ev) select to notice ctx.Done() before
// sending. Because those ctx values can differ, there was a race where the turn /
// session context could complete and close p.out while the agent goroutine was
// still publishing using a different (not-yet-done) ctx. In that window,
// Publish could attempt to send on a closed channel, causing:
//
//	panic: send on closed channel
//
// To avoid this, we treat New(ctx) as the signal to *begin* shutdown, but only
// close the channel once all in-flight Publish calls have drained:
//   - Publish rejects new sends once closing is true.
//   - A WaitGroup tracks active Publish calls.
//   - The goroutine started in New waits on ctx.Done(), marks closing, waits
//     for the WaitGroup to reach zero, and only then closes p.out.
//
// This keeps the EventOutFactory contract (Events() closes when ctx.Done()) while
// ensuring that no goroutine can send on a closed channel, regardless of which
// ctx it uses for Publish.
type eventPublisher struct {
	out     chan events.Event
	mu      sync.Mutex
	closing bool
	wg      sync.WaitGroup
}

func (p *eventPublisher) Publish(ctx context.Context, ev events.Event) bool {
	// Block new publishes after closing has started.
	p.mu.Lock()
	if p.closing {
		p.mu.Unlock()
		return false
	}
	p.wg.Add(1)
	p.mu.Unlock()
	defer p.wg.Done()

	select {
	case <-ctx.Done():
		return false
	case p.out <- ev:
		return true
	}
}

func (p *eventPublisher) Events() <-chan events.Event { return p.out }
