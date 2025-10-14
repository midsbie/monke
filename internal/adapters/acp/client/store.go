package acpclient

import (
	"sync"

	"github.com/coder/acp-go-sdk"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/pkg/acp/client"
)

var _ client.SessionStore = (*Store)(nil)

// Store implements client.SessionStore for ACP client adapters.
type Store struct {
	mu       sync.RWMutex
	sessions map[string]client.Session
	fs       appclient.FS
}

// NewStore constructs a new ACPClientSessionStore.
func NewStore(fs appclient.FS) *Store {
	return &Store{sessions: make(map[string]client.Session), fs: fs}
}

// Create implements client.SessionStore.
func (s *Store) Create(tr client.Transport, params acp.NewSessionResponse) (client.Session, error) {
	a := NewClientSessionAdapter(string(params.SessionId), tr, s.fs)
	s.mu.Lock()
	s.sessions[a.ID()] = a
	s.mu.Unlock()
	return a, nil
}

// Get implements client.SessionStore.
func (s *Store) Get(id acp.SessionId) (client.Session, bool) {
	s.mu.RLock()
	sess, ok := s.sessions[string(id)]
	s.mu.RUnlock()
	return sess, ok
}

// Delete implements client.SessionStore.
func (s *Store) Delete(id acp.SessionId) bool {
	s.mu.Lock()
	sess, ok := s.sessions[string(id)]
	if ok {
		_ = sess.Close()
		delete(s.sessions, string(id))
	}
	s.mu.Unlock()
	return ok
}

// Close implements client.SessionStore.
func (s *Store) Close() error {
	s.mu.Lock()
	sessions := make([]client.Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		sessions = append(sessions, sess)
	}
	s.sessions = make(map[string]client.Session)
	s.mu.Unlock()

	var firstErr error
	for _, sess := range sessions {
		if err := sess.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
