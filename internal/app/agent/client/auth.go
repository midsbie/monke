package client

import (
	"sync"
)

// authPort coordinates tool authorization requests and responses.
type authPort struct {
	mu      sync.RWMutex
	pending map[string]chan bool // callID → response channel
}

func newAuthPort() AuthPort {
	return &authPort{
		pending: make(map[string]chan bool),
	}
}

// Begin registers a pending authorization request and returns a channel
// that will receive the user's decision.
func (a *authPort) Begin(callID, name, preview string) (<-chan bool, func()) {
	a.mu.Lock()
	defer a.mu.Unlock()

	ch := make(chan bool, 1)
	a.pending[callID] = ch

	cancel := func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if pending, ok := a.pending[callID]; ok {
			close(pending)
			delete(a.pending, callID)
		}
	}

	return ch, cancel
}

// Respond delivers the user's authorization decision for a pending request.
// Returns true if the request was found and answered, false otherwise.
func (a *authPort) Respond(callID string, allow bool) bool {
	a.mu.RLock()
	ch, ok := a.pending[callID]
	a.mu.RUnlock()

	if !ok {
		return false
	}

	select {
	case ch <- allow:
		a.mu.Lock()
		close(ch)
		delete(a.pending, callID)
		a.mu.Unlock()
		return true
	default:
		return false
	}
}
