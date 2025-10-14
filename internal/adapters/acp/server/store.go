package acp

import (
	"context"
	"sync"

	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/agent"
	appagent "github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/pkg/acp/server"
)

// Compile-time checks
var _ server.ACPSessionStore = (*Store)(nil)

// Store implements server.ACPSessionStore.
// It acts as a registry for active sessions, using a transport-agnostic
// SessionFactory to create new session instances.
type Store struct {
	mu       sync.RWMutex
	factory  appagent.SessionFactory
	sessions map[string]server.ACPSession
}

// NewStore constructs a new Store.
func NewStore(factory appagent.SessionFactory) *Store {
	return &Store{factory: factory, sessions: make(map[string]server.ACPSession)}
}

// Create creates a core session via the factory, wraps it in a transport-specific
// adapter, and registers it.
func (s *Store) Create(ctx context.Context, conn acp.Client, params acp.NewSessionRequest) (server.ACPSession, error) {
	// Temporary: allow-all authorizer. This can be replaced by a bridge that
	// coordinates with the stdio client via RequestPermission.
	allowAll := authorizerFunc(func(ctx context.Context, tool tools.ToolProvider, preview string, callID string) (agent.AuthorizationResult, error) {
		return agent.AuthorizationResult{Status: agent.ToolAuthApproved}, nil
	})

	coreSess, err := s.factory.Create(ctx, allowAll)
	if err != nil {
		return nil, err
	}

	adapter := NewSessionAdapter(coreSess, conn)

	s.mu.Lock()
	s.sessions[adapter.ID()] = adapter
	s.mu.Unlock()
	return adapter, nil
}

// Get retrieves a session by its ID.
func (s *Store) Get(id string) (server.ACPSession, bool) {
	s.mu.RLock()
	sess, ok := s.sessions[id]
	s.mu.RUnlock()
	return sess, ok
}

// Delete closes and removes a session by its ID.
func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	sess, ok := s.sessions[id]
	if ok {
		delete(s.sessions, id)
	}
	s.mu.Unlock()
	if ok {
		_ = sess.Close()
	}
	return ok
}

// CloseAll closes and removes all sessions.
func (s *Store) CloseAll() {
	s.mu.Lock()
	sessionsToClose := make([]server.ACPSession, 0, len(s.sessions))
	for _, sess := range s.sessions {
		sessionsToClose = append(sessionsToClose, sess)
	}
	s.sessions = make(map[string]server.ACPSession)
	s.mu.Unlock()

	for _, sess := range sessionsToClose {
		_ = sess.Close()
	}
}

// authorizerFunc adapts a function to agent.Authorizer.
type authorizerFunc func(ctx context.Context, tool tools.ToolProvider, preview string, callID string) (agent.AuthorizationResult, error)

func (f authorizerFunc) Authorize(ctx context.Context, tool tools.ToolProvider, preview string, callID string) (agent.AuthorizationResult, error) {
	return f(ctx, tool, preview, callID)
}
