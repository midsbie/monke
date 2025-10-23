package client

import (
	"sync"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/pkg/concurrency"
	"log/slog"
)

var _ EventBus = (*eventBus)(nil)

// eventBus provides a bounded, backpressured event stream per session.
type eventBus struct {
	q    *concurrency.BlockingQueue[events.Event]
	ch   chan events.Event
	once sync.Once
}

func newEventBus(capacity int) *eventBus {
	bus := &eventBus{
		q: concurrency.NewBlockingQueue(
			concurrency.WithCapacity[events.Event](capacity),
			concurrency.WithDefaultOverflowPolicy[events.Event](concurrency.DropOldest),
		),
		ch: make(chan events.Event, capacity),
	}

	go func() {
		slog.Info("Event bus loop starting")
		for {
			ev, ok := bus.q.Pop()
			if !ok {
				close(bus.ch)
				slog.Info("Event bus loop exiting")
				return
			}

			slog.Debug("Event bus loop publishing event", "event", ev)
			bus.ch <- ev
		}
	}()
	return bus
}

// Publish enqueues an event with drop-oldest policy.
func (b *eventBus) Publish(ev events.Event) error {
	res, err := b.q.Push(ev)
	if err != nil {
		slog.Error("Event enqueue error", "event", ev, "error", err)
		return err
	} else if !res.Enqueued {
		slog.Warn("Event dropped due to full queue", "event", ev)
	} else if res.Dropped > 0 {
		slog.Warn("Event enqueued with evictions", "event", ev, "dropped", res.Dropped)
	}

	slog.Debug("Event enqueued ", "event", ev)
	return nil
}

// C returns a read-only channel for subscribers.
func (b *eventBus) C() <-chan events.Event { return b.ch }

// Close stops the bus and closes the events channel.
func (b *eventBus) Close() { b.q.Close() }
