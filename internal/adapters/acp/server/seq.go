package acp

import (
	"context"
	"sync"
	"time"
)

// seqState tracks per-session sequencing and transport state.
// - assigned: last sequence assigned at publish time
// - transported: last sequence successfully transported (SessionUpdate completed)
type seqState struct {
	mu          sync.Mutex
	assigned    uint64
	transported uint64
	notify      chan struct{}
}

func newSeqState() *seqState { return &seqState{notify: make(chan struct{})} }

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
		close(s.notify)
		s.notify = make(chan struct{})
	}
	s.mu.Unlock()
}

// WaitTransported blocks until transported >= target, ctx is done, or an optional timeout is reached.
// Uses a short polling loop; kept simple and context-aware.
func (s *seqState) WaitTransported(ctx context.Context, target uint64, opts ...WaitOpt) bool {
	if target == 0 {
		return true
	}

	c := WaitOpts{}
	for _, opt := range opts {
		opt(&c)
	}

	var deadline <-chan time.Time
	if c.timeout > 0 {
		t := time.NewTimer(c.timeout)
		defer t.Stop()
		deadline = t.C
	}

	for {
		s.mu.Lock()
		if s.transported >= target {
			s.mu.Unlock()
			return true
		}
		ch := s.notify
		s.mu.Unlock()

		select {
		case <-ctx.Done():
			return false
		case <-deadline:
			return false
		case <-ch:
		}
	}
}

// WaitOpts configures WaitTransported behavior.
type WaitOpts struct {
	timeout time.Duration
}

// WaitOpt applies a WaitOpts mutation.
type WaitOpt func(*WaitOpts)

// WithTimeout sets a maximum wait duration; zero disables timeout.
func WithTimeout(d time.Duration) WaitOpt { return func(o *WaitOpts) { o.timeout = d } }
