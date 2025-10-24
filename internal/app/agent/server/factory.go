package server

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/midsbie/monke/internal/agent"
	appagent "github.com/midsbie/monke/internal/app/agent"
)

// AgentFactory defines a function that can create a new agent.
type AgentFactory func() (*agent.Agent, error)

// SessionFactory implements coresession.SessionFactory.
type sessionFactory struct {
	agentFactory AgentFactory
}

// NewFactory creates a new session factory instance.
func NewFactory(agentFactory AgentFactory) (appagent.SessionFactory, error) {
	if agentFactory == nil {
		return nil, fmt.Errorf("agent factory is required")
	}
	return &sessionFactory{agentFactory: agentFactory}, nil
}

// Create creates a new conversational session.
func (f *sessionFactory) Create(ctx context.Context, af appagent.AuthorizerFactory, ef appagent.EventOutFactory) (appagent.ServerSession, error) {
	sessionID := uuid.New().String()

	ag, err := f.agentFactory()
	if err != nil {
		return nil, fmt.Errorf("failed to create agent: %w", err)
	}

	auth := af.New(sessionID)
	sess := newServerSession(ctx, sessionID, ag, auth, ef)
	return sess, nil
}
