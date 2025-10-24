package acp

import (
	"context"
	appagent "github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/events"
)

// seqEvent wraps a transportable event with an assigned sequence number.
// It intentionally does NOT implement events.Transportable so mapping code
// can unwrap to the underlying concrete type for type switches.
// eventPublisher assigns a sequence at publish time and forwards the event.
type eventPublisher struct {
	out chan events.Event
	seq *seqState
}

func newEventPublisher(ctx context.Context, seq *seqState) appagent.EventOut {
	p := &eventPublisher{out: make(chan events.Event, 16), seq: seq}
	// Close the events stream when the provided context is done.
	go func() {
		<-ctx.Done()
		close(p.out)
	}()
	return p
}

// publisherFactory implements appagent.EventOutFactory for ACP.
type publisherFactory struct{ seq *seqState }

func (f *publisherFactory) New(ctx context.Context) appagent.EventOut {
	return newEventPublisher(ctx, f.seq)
}

func (p *eventPublisher) Publish(ctx context.Context, ev events.Event) bool {
	select {
	case <-ctx.Done():
		return false
	default:
	}

	// Only transportable events go over ACP; stamp seq for them
	if t, ok := ev.(events.Transportable); ok && p.seq != nil {
		se := events.Sequenced{Seq: p.seq.Next(), T: t}
		select {
		case <-ctx.Done():
			return false
		case p.out <- se:
			return true
		}
	}

	// Non-transportable events are forwarded as-is
	select {
	case <-ctx.Done():
		return false
	case p.out <- ev:
		return true
	}
}

func (p *eventPublisher) Events() <-chan events.Event { return p.out }
