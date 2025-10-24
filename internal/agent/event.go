package agent

import (
	"context"
	"github.com/midsbie/monke/internal/events"
)

// sendEvent publishes an event via the provided publisher; returns false if ctx is done first.
func sendEvent(ctx context.Context, pub EventPublisher, ev events.Event) bool {
	if pub == nil {
		return false
	}
	return pub.Publish(ctx, ev)
}
