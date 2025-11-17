package acp

import (
	"context"

	appagent "github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/events"
)

type eventPublisher struct {
	out chan events.Event
}

// publisherFactory implements appagent.EventOutFactory for ACP.
type publisherFactory struct{}

func (f *publisherFactory) New(ctx context.Context) appagent.EventOut {
	p := &eventPublisher{out: make(chan events.Event, 16)}
	// Close the events stream when the provided context is done.
	go func() {
		<-ctx.Done()
		close(p.out)
	}()
	return p
}

func (p *eventPublisher) Publish(ctx context.Context, ev events.Event) bool {
	select {
	case <-ctx.Done():
		return false
	case p.out <- ev:
		return true
	}
}

func (p *eventPublisher) Events() <-chan events.Event { return p.out }
