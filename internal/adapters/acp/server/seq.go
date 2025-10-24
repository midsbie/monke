package acp

import (
	"context"
	"sync"
	"time"
)

const defaultPollInterval = time.Millisecond

// seqState tracks per-session sequencing and transport state.
// - assigned: last sequence assigned at publish time
// - transported: last sequence successfully transported (SessionUpdate completed)
type seqState struct {
	mu          sync.Mutex
	assigned    uint64
	transported uint64
}

func newSeqState() *seqState { return &seqState{} }

// Next assigns and returns the next sequence value.
func (s *seqState) Next() uint64 {
	s.mu.Lock()
	s.assigned++
	v := s.assigned
	s.mu.Unlock()
	return v
}

// LastAssigned returns the last assigned sequence.
func (s *seqState) LastAssigned() uint64 {
	s.mu.Lock()
	v := s.assigned
	s.mu.Unlock()
	return v
}

// MarkTransported marks seq as transported if it advances the watermark.
func (s *seqState) MarkTransported(seq uint64) {
	s.mu.Lock()
	if seq > s.transported {
		s.transported = seq
	}
	s.mu.Unlock()
}

// WaitTransported blocks until transported >= target, ctx is done, or an optional timeout is reached.
// Uses a short polling loop; kept simple and context-aware.
func (s *seqState) WaitTransported(ctx context.Context, target uint64, opts ...WaitOpt) bool {
	if target == 0 {
		return true
	}

	c := WaitOpts{poll: defaultPollInterval}
	for _, opt := range opts {
		opt(&c)
	}

	var deadline <-chan time.Time
	if c.timeout > 0 {
		t := time.NewTimer(c.timeout)
		defer t.Stop()
		deadline = t.C
	}

	poll := c.poll
	if poll <= 0 {
		poll = defaultPollInterval
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		s.mu.Lock()
		ok := s.transported >= target
		s.mu.Unlock()
		if ok {
			return true
		}

		select {
		case <-ctx.Done():
			return false
		case <-deadline:
			return false
		case <-ticker.C:
		}
	}
}

// WaitOpts configures WaitTransported behavior.
type WaitOpts struct {
	timeout time.Duration
	poll    time.Duration
}

// WaitOpt applies a WaitOpts mutation.
type WaitOpt func(*WaitOpts)

// WithTimeout sets a maximum wait duration; zero disables timeout.
func WithTimeout(d time.Duration) WaitOpt { return func(o *WaitOpts) { o.timeout = d } }

// WithPollInterval overrides the polling interval used while waiting.
func WithPollInterval(d time.Duration) WaitOpt { return func(o *WaitOpts) { o.poll = d } }
