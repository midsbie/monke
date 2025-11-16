package main

import (
	"sync"

	"github.com/midsbie/monke/internal/commands"
	"github.com/midsbie/monke/internal/events"
)

// SessionBus is a thread-safe wrapper around a session's event bus.
// It allows the underlying bus to be swapped atomically during session
// recreation without requiring dependent components to be recreated.
type SessionBus struct {
	mu  sync.RWMutex
	bus commands.Publisher
}

// NewSessionBus creates a new SessionBus wrapping the given publisher.
func NewSessionBus(bus commands.Publisher) *SessionBus {
	return &SessionBus{bus: bus}
}

// Publish forwards the event to the current underlying bus.
// It is safe to call concurrently with Swap.
func (sb *SessionBus) Publish(ev events.Event) error {
	sb.mu.RLock()
	defer sb.mu.RUnlock()

	if sb.bus == nil {
		return events.ErrBusClosed
	}

	return sb.bus.Publish(ev)
}

// Swap atomically replaces the underlying bus with a new one.
// This is used during session recreation to redirect events to the new session.
func (sb *SessionBus) Swap(bus commands.Publisher) {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	sb.bus = bus
}
