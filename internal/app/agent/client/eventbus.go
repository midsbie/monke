package client

import (
	"sync"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/pkg/concurrency"
	"github.com/rs/zerolog/log"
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
		log.Info().Msg("Event bus loop starting")
		for {
			ev, ok := bus.q.Pop()
			if !ok {
				close(bus.ch)
				log.Info().Msg("Event bus loop exiting")
				return
			}

			log.Debug().Interface("event", ev).Msg("Event bus loop publishing event")
			bus.ch <- ev
		}
	}()
	return bus
}

// Publish enqueues an event with drop-oldest policy.
func (b *eventBus) Publish(ev events.Event) error {
	res, err := b.q.Push(ev)
	if err != nil {
		log.Error().Interface("event", ev).Err(err).Msg("Event enqueue error")
		return err
	} else if !res.Enqueued {
		log.Warn().Interface("event", ev).Msg("Event dropped due to full queue")
	} else if res.Dropped > 0 {
		log.Warn().Interface("event", ev).Int("dropped", res.Dropped).Msg("Event enqueued with evictions")
	}
	return nil
}

// C returns a read-only channel for subscribers.
func (b *eventBus) C() <-chan events.Event { return b.ch }

// Close stops the bus and closes the events channel.
func (b *eventBus) Close() { b.q.Close() }
