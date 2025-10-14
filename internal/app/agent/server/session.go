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
	StreamWithToolExecution(ctx context.Context, userText string, auth agent.Authorizer) (*agent.Stream, error)
}

// serverSession implements the Session interface.
type serverSession struct {
	id         string
	streamer   turnStreamer
	authorizer agent.Authorizer

	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	closed bool
	turn   *turn
}

func newServerSession(ctx context.Context, id string, ag turnStreamer, auth agent.Authorizer) *serverSession {
	ctx, cancel := context.WithCancel(ctx)
	return &serverSession{
		id:         id,
		streamer:   ag,
		authorizer: auth,
		ctx:        ctx,
		cancel:     cancel,
	}
}

func (s *serverSession) ID() string {
	return s.id
}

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

	turnCtx, cancel := context.WithCancel(s.ctx)
	s.mu.Unlock()

	t, err := newTurn(turnCtx, s.streamer, s.authorizer, text)
	if err != nil {
		cancel()
		return nil, err
	}

	s.mu.Lock()
	s.turn = t
	s.mu.Unlock()

	// cleanup hook - wait for completion, then release context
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

func (s *serverSession) Cancel() {
	// Cancel only the active turn, not the entire session
	s.mu.Lock()
	t := s.turn
	s.mu.Unlock()
	if t != nil {
		t.Cancel()
	}
}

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
