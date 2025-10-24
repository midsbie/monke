package agent

import (
	"context"
	"github.com/midsbie/monke/internal/events"
)

// EventPublisher is a minimal output port for the agent to emit events.
// Implementations may stamp metadata (e.g., sequence numbers) and forward
// to transport or fanout systems. Publish should respect ctx and return
// false if the event was not enqueued due to cancellation.
type EventPublisher interface {
	Publish(ctx context.Context, ev events.Event) bool
}
