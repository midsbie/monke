package client

import acp "github.com/coder/acp-go-sdk"

// Storage and routing of sessions by SessionId.
type SessionStore interface {
	Create(tr Transport, resp acp.NewSessionResponse) (Session, error)
	Get(id acp.SessionId) (Session, bool)
	Delete(id acp.SessionId) bool
	Close() error
}

// Per-session handle, returned by Client.NewSession.
type Session interface {
	acp.Client
	Close() error
}
