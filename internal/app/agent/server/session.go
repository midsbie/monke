package server

import (
	"context"
	"fmt"
	"sync"

	"github.com/midsbie/monke/internal/agent"
	appagent "github.com/midsbie/monke/internal/app/agent"
)

// turnStreamer defines the minimal agent capability sessions depend on.
type turnStreamer interface {
	StreamWithToolExecution(ctx context.Context, userText string, auth agent.Authorizer, pub agent.EventPublisher) (*agent.Stream, error)
}

// serverSession implements the Session interface.
type serverSession struct {
	id         string
	streamer   turnStreamer
	authorizer agent.Authorizer
	outFactory appagent.EventOutFactory

	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	closed bool
	turn   *turn
}

// newServerSession creates a new session instance.
func newServerSession(ctx context.Context, id string, ag turnStreamer, auth agent.Authorizer, ef appagent.EventOutFactory) *serverSession {
	ctx, cancel := context.WithCancel(ctx)
	return &serverSession{
		id:         id,
		streamer:   ag,
		authorizer: auth,
		outFactory: ef,
		ctx:        ctx,
		cancel:     cancel,
	}
}

// ID returns the session's unique identifier.
func (s *serverSession) ID() string {
	return s.id
}

// StartTurn starts a new turn with the given user text.
func (s *serverSession) StartTurn(ctx context.Context, text string) (appagent.Turn, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, fmt.Errorf("session is closed")
	}

	if s.turn != nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("turn already active")
	}

	turnCtx, cancel := context.WithCancel(ctx)
	s.mu.Unlock()

	out := s.outFactory.New(turnCtx)
	t, err := newTurn(turnCtx, s.streamer, s.authorizer, text, out)
	if err != nil {
		cancel()
		return nil, err
	}

	s.mu.Lock()
	s.turn = t
	s.mu.Unlock()

	go func(t *turn, cancel context.CancelFunc) {
		_ = t.Wait() // wait for natural completion
		cancel()     // then release the turn-scoped context
		s.mu.Lock()
		if s.turn == t {
			s.turn = nil
		}
		s.mu.Unlock()
	}(t, cancel)

	return t, nil
}

// Cancel cancels the active turn, if any.
func (s *serverSession) Cancel() {
	s.mu.Lock()
	t := s.turn
	s.mu.Unlock()
	if t != nil {
		t.Cancel()
	}
}

// Close closes the session, cancelling any active turn.
func (s *serverSession) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	t := s.turn
	s.mu.Unlock()

	if t != nil {
		t.Cancel()
		_ = t.Wait()
	}

	s.cancel()
	return nil
}
