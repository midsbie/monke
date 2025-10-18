package currentprompt

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrPromptActive   = errors.New("a prompt is already active")
	ErrNoActivePrompt = errors.New("no active prompt")
)

type CurrentPrompt struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (cp *CurrentPrompt) IsActive() bool {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	return cp.cancel != nil
}

// Start installs c as the active cancel func if none active.
func (cp *CurrentPrompt) Start(c context.CancelFunc) error {
	cp.mu.Lock()
	defer cp.mu.Unlock()

	if cp.cancel != nil {
		return ErrPromptActive
	}

	cp.cancel = c
	return nil
}

// Cancel cancels the active prompt (if any) and clears state.
func (cp *CurrentPrompt) Cancel() error {
	// Extract and clear under lock to make operation idempotent.
	cp.mu.Lock()
	c := cp.cancel
	cp.cancel = nil
	cp.mu.Unlock()

	if c == nil {
		return ErrNoActivePrompt
	}

	c()
	return nil
}

// Clear forcibly forgets the active cancel func without calling it (rarely needed).
func (cp *CurrentPrompt) Clear() {
	cp.mu.Lock()
	cp.cancel = nil
	cp.mu.Unlock()
}
