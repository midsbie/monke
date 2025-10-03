package core

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/tools"
	"github.com/rs/zerolog/log"
)

// session implements the Session interface
type session struct {
	id         string
	agent      *agent.Agent
	authorizer Authorizer
	events     chan Event
	ctx        context.Context
	cancel     context.CancelFunc
	closed     bool
	mu         sync.Mutex
}

// newSession creates a new session instance
func newSession(ctx context.Context, id string, ag *agent.Agent, auth Authorizer) *session {
	ctx, cancel := context.WithCancel(ctx)
	return &session{
		id:         id,
		agent:      ag,
		authorizer: auth,
		events:     make(chan Event, 16),
		ctx:        ctx,
		cancel:     cancel,
	}
}

func (s *session) ID() string {
	return s.id
}

func (s *session) SendUserMessage(ctx context.Context, text string) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return fmt.Errorf("session is closed")
	}
	s.mu.Unlock()

	log.Info().Str("session_id", s.id).Msg("Processing user message")

	// Create an adapter that bridges the agent's Authorizer interface to our session-aware Authorizer
	authAdapter := &authorizerAdapter{
		sessionID:  s.id,
		authorizer: s.authorizer,
	}

	// Start agent stream
	stream, err := s.agent.StreamWithToolExecution(ctx, text, authAdapter)
	if err != nil {
		return fmt.Errorf("failed to start agent stream: %w", err)
	}

	// Bridge agent events to session events in a goroutine
	go s.bridgeEvents(stream)

	return nil
}

func (s *session) Events() <-chan Event {
	return s.events
}

func (s *session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	log.Info().Str("session_id", s.id).Msg("Closing session")
	s.closed = true
	s.cancel()
	close(s.events)

	return nil
}

// bridgeEvents forwards events from agent stream to session event channel
func (s *session) bridgeEvents(stream *agent.Stream) {
	defer func() {
		stream.Cancel()
		stream.Wait()
	}()

	for ev := range stream.C {
		select {
		case s.events <- ev:
		case <-s.ctx.Done():
			log.Debug().Str("session_id", s.id).Msg("Session context cancelled, stopping event bridge")
			return
		}
	}
}

// authorizerAdapter adapts the agent.Authorizer interface to our session-aware Authorizer
type authorizerAdapter struct {
	sessionID  string
	authorizer Authorizer
}

func (a *authorizerAdapter) Authorize(ctx context.Context, tool tools.ToolProvider, preview string) (agent.AuthorizationResult, error) {
	req := ToolAuthRequest{
		SessionID: a.sessionID,
		ToolName:  tool.HumanName(),
		Preview:   preview,
	}

	decision, err := a.authorizer.Authorize(ctx, req)
	if err != nil {
		return agent.AuthorizationResult{
			Status: agent.ToolAuthDeniedPrepError,
			Reason: err.Error(),
		}, err
	}

	if decision.Allowed {
		return agent.AuthorizationResult{
			Status: agent.ToolAuthApproved,
		}, nil
	}

	return agent.AuthorizationResult{
		Status: agent.ToolAuthDeniedByUser,
		Reason: decision.Reason,
	}, nil
}

// generateSessionID creates a unique session identifier
func generateSessionID() string {
	return uuid.New().String()
}
