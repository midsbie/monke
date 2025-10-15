package server

import (
	"context"
	"fmt"
	"io"

	acp "github.com/coder/acp-go-sdk"
)

type Server struct {
	conn  *acp.AgentSideConnection
	store ACPSessionStore
}

// Option configures the Server at construction time.
type Option func(*Server)

// NewServer creates a ACP server.
func NewServer(in io.Reader, out io.Writer, store ACPSessionStore, opts ...Option) *Server {
	s := &Server{store: store}

	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}

	conn := acp.NewAgentSideConnection(s, out, in)
	s.conn = conn
	return s
}

// Run wires the agent to stdio and blocks until the peer disconnects.
func (s *Server) Run() error {
	if s.store == nil {
		return fmt.Errorf("stdio server: session store not configured (use WithSessionStore)")
	}

	// Block until disconnected.
	<-s.conn.Done()
	// Ensure all sessions are closed on disconnect.
	s.store.CloseAll()

	return nil
}

// Authenticate implements acp.Agent.
func (s *Server) Authenticate(ctx context.Context, _ acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, nil
}

// Initialize implements acp.Agent.
func (s *Server) Initialize(ctx context.Context, _ acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{
		ProtocolVersion:   acp.ProtocolVersionNumber,
		AgentCapabilities: acp.AgentCapabilities{},
	}, nil
}

// NewSession implements acp.Agent.
func (s *Server) NewSession(ctx context.Context, req acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	sess, err := s.store.Create(ctx, s.conn, req)
	if err != nil {
		return acp.NewSessionResponse{}, err
	}
	return acp.NewSessionResponse{SessionId: acp.SessionId(sess.ID())}, nil
}

// Cancel implements acp.Agent.
func (s *Server) Cancel(ctx context.Context, p acp.CancelNotification) error {
	sess, ok := s.store.Get(string(p.SessionId))
	if ok {
		sess.Cancel()
	}
	return nil
}

// Prompt implements acp.Agent.
// Delegates to the session adapter, which handles agent execution and event streaming.
func (s *Server) Prompt(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error) {
	// Ensure the session exists.
	sid := string(req.SessionId)
	sess, ok := s.store.Get(sid)
	if !ok {
		return acp.PromptResponse{}, fmt.Errorf("session %s not found", sid)
	}

	res, err := sess.Prompt(ctx, req)
	if err != nil {
		return acp.PromptResponse{}, err
	}
	return res, nil
}

// SetSessionMode implements acp.Agent.
func (s *Server) SetSessionMode(ctx context.Context, req acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	sid := string(req.SessionId)
	sess, ok := s.store.Get(sid)
	if !ok {
		return acp.SetSessionModeResponse{}, fmt.Errorf("session %s not found", sid)
	}

	if err := sess.SetMode(ctx, req); err != nil {
		return acp.SetSessionModeResponse{}, err
	}
	return acp.SetSessionModeResponse{}, nil
}

// SetSessionModel implements acp.Agent.
func (s *Server) SetSessionModel(ctx context.Context, req acp.SetSessionModelRequest) (acp.SetSessionModelResponse, error) {
	sid := string(req.SessionId)
	sess, ok := s.store.Get(sid)
	if !ok {
		return acp.SetSessionModelResponse{}, fmt.Errorf("session %s not found", sid)
	}

	if err := sess.SetModel(ctx, req); err != nil {
		return acp.SetSessionModelResponse{}, err
	}
	return acp.SetSessionModelResponse{}, nil
}
