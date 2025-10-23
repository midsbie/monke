package agent

import (
	"context"

	"github.com/midsbie/monke/internal/events"
)

// sendEvent attempts to send ev to ch; it returns true when the event was sent,
// and false if the context is done before sending (caller should abort).
func sendEvent(ctx context.Context, ch chan<- events.Event, ev events.Event) bool {
	select {
	case <-ctx.Done():
		return false

	case ch <- ev:
		return true
	}
}
