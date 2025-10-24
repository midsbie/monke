package acp

import (
	"context"
	"sync"

	acp "github.com/coder/acp-go-sdk"
	appagent "github.com/midsbie/monke/internal/app/agent"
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
	// Create a lazy authorizer that will get the session ID after session creation
	var sessionIDRef string
	// Shared per-session sequence state for ordered updates and auth RPC bridging
	seq := newSeqState()
	auth := newLazyRPCAuthorizer(conn, &sessionIDRef, seq)

	coreSess, err := s.factory.Create(ctx, auth)
	if err != nil {
		return nil, err
	}

	adapter := NewSessionAdapter(coreSess, conn, seq)

	// Now set the session ID in the lazy authorizer
	sessionIDRef = adapter.ID()

	s.mu.Lock()
	s.sessions[sessionIDRef] = adapter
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
