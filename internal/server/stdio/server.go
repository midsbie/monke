package stdio

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/midsbie/monke/internal/core"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/pkg/protocol"
	"github.com/rs/zerolog/log"
)

// Server implements a stdio-based transport for the core engine
type Server struct {
	engine      core.Engine
	in          io.Reader
	out         io.Writer
	sessions    map[string]core.Session
	authPending map[string]chan bool // corr_id -> response channel
	mu          sync.Mutex
	ctx         context.Context
	cancel      context.CancelFunc
}

// NewServer creates a new stdio server
func NewServer(engine core.Engine, in io.Reader, out io.Writer) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{
		engine:      engine,
		in:          in,
		out:         out,
		sessions:    make(map[string]core.Session),
		authPending: make(map[string]chan bool),
		ctx:         ctx,
		cancel:      cancel,
	}
}

// Run starts the server and blocks until context is cancelled or EOF
func (s *Server) Run() error {
	defer s.cleanup()

	scanner := bufio.NewScanner(s.in)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		if err := s.handleMessage(line); err != nil {
			log.Error().Err(err).Msg("Failed to handle message")
			s.sendError("", err.Error())
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scanner error: %w", err)
	}

	return nil
}

// Stop gracefully stops the server
func (s *Server) Stop() {
	s.cancel()
}

func (s *Server) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Close all sessions
	for id, sess := range s.sessions {
		log.Info().Str("session_id", id).Msg("Closing session during cleanup")
		sess.Close()
	}

	s.sessions = make(map[string]core.Session)
}

func (s *Server) handleMessage(data []byte) error {
	msgType, payload, err := protocol.Decode(data)
	if err != nil {
		return fmt.Errorf("failed to decode message: %w", err)
	}

	switch msgType {
	case protocol.MsgTypeCreateSession:
		return s.handleCreateSession(payload.(*protocol.CreateSessionRequest))
	case protocol.MsgTypeSendUserMessage:
		return s.handleSendUserMessage(payload.(*protocol.SendUserMessageRequest))
	case protocol.MsgTypeAuthorizeTool:
		return s.handleAuthorizeTool(payload.(*protocol.AuthorizeToolRequest))
	case protocol.MsgTypeCloseSession:
		return s.handleCloseSession(payload.(*protocol.CloseSessionRequest))
	default:
		return fmt.Errorf("unknown message type: %s", msgType)
	}
}

func (s *Server) handleCreateSession(req *protocol.CreateSessionRequest) error {
	cfg := core.SessionConfig{
		MaxRounds: req.MaxRounds,
		Timeout:   time.Duration(req.TimeoutMs) * time.Millisecond,
	}

	// Set defaults if not specified
	if cfg.MaxRounds == 0 {
		cfg.MaxRounds = 100
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 180 * time.Second
	}

	// Create authorizer for this session
	auth := &serverAuthorizer{server: s}

	sess, err := s.engine.StartSession(s.ctx, cfg, auth)
	if err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}

	s.mu.Lock()
	s.sessions[sess.ID()] = sess
	s.mu.Unlock()

	// Start event forwarding goroutine
	go s.forwardEvents(sess)

	// Send response
	resp := &protocol.CreateSessionResponse{
		SessionID: sess.ID(),
	}
	return s.sendMessage(protocol.MsgTypeSessionCreated, resp)
}

func (s *Server) handleSendUserMessage(req *protocol.SendUserMessageRequest) error {
	s.mu.Lock()
	sess, ok := s.sessions[req.SessionID]
	s.mu.Unlock()

	if !ok {
		return fmt.Errorf("session not found: %s", req.SessionID)
	}

	return sess.SendUserMessage(s.ctx, req.Text)
}

func (s *Server) handleAuthorizeTool(req *protocol.AuthorizeToolRequest) error {
	s.mu.Lock()
	respCh, ok := s.authPending[req.CorrID]
	if ok {
		delete(s.authPending, req.CorrID)
	}
	s.mu.Unlock()

	if !ok {
		return fmt.Errorf("no pending authorization for corr_id: %s", req.CorrID)
	}

	// Send decision to waiting authorizer
	select {
	case respCh <- req.Allowed:
	default:
		log.Warn().Str("corr_id", req.CorrID).Msg("Authorization response channel blocked")
	}

	return nil
}

func (s *Server) handleCloseSession(req *protocol.CloseSessionRequest) error {
	s.mu.Lock()
	sess, ok := s.sessions[req.SessionID]
	if ok {
		delete(s.sessions, req.SessionID)
	}
	s.mu.Unlock()

	if !ok {
		return fmt.Errorf("session not found: %s", req.SessionID)
	}

	return sess.Close()
}

// forwardEvents reads events from session and forwards to stdout
func (s *Server) forwardEvents(sess core.Session) {
	sessionID := sess.ID()
	log.Debug().Str("session_id", sessionID).Msg("Starting event forwarding")

	for ev := range sess.Events() {
		if err := s.forwardEvent(sessionID, ev); err != nil {
			log.Error().Err(err).Str("session_id", sessionID).Msg("Failed to forward event")
		}
	}

	log.Debug().Str("session_id", sessionID).Msg("Event forwarding stopped")
}

func (s *Server) forwardEvent(sessionID string, ev core.Event) error {
	switch e := ev.(type) {
	case core.AssistantMessageEvent:
		// Extract text from message
		text := modelclient.TextFromMessage(e.Message)
		event := &protocol.AssistantChunkEvent{
			SessionID: sessionID,
			Text:      text,
		}
		if err := s.sendMessage(protocol.MsgTypeAssistantChunk, event); err != nil {
			return err
		}
		// Send done event
		doneEvent := &protocol.AssistantDoneEvent{SessionID: sessionID}
		if err := s.sendMessage(protocol.MsgTypeAssistantDone, doneEvent); err != nil {
			return err
		}
		// Send usage
		usageEvent := &protocol.UsageEvent{
			SessionID: sessionID,
			In:        e.Usage.Input,
			Out:       e.Usage.Output,
			Cached:    e.Usage.Cached,
		}
		return s.sendMessage(protocol.MsgTypeUsage, usageEvent)

	case core.ToolCallStartEvent:
		event := &protocol.ToolStartEvent{
			SessionID: sessionID,
			Name:      e.Tool.HumanName(),
			Preview:   e.Preview,
		}
		return s.sendMessage(protocol.MsgTypeToolStart, event)

	case core.ToolResultEvent:
		event := &protocol.ToolEndEvent{
			SessionID: sessionID,
			Name:      e.Tool.HumanName(),
			Summary:   e.Summary,
			Ms:        e.Duration.Milliseconds(),
			Metrics:   e.Metrics,
		}
		return s.sendMessage(protocol.MsgTypeToolEnd, event)

	case core.UsageUpdateEvent:
		event := &protocol.UsageEvent{
			SessionID: sessionID,
			In:        e.Usage.Input,
			Out:       e.Usage.Output,
			Cached:    e.Usage.Cached,
		}
		return s.sendMessage(protocol.MsgTypeUsage, event)

	case core.TerminatedEvent:
		event := &protocol.TerminatedEvent{
			SessionID: sessionID,
			Status:    string(e.Status),
		}
		return s.sendMessage(protocol.MsgTypeTerminated, event)

	case core.ErrorEvent:
		event := &protocol.ErrorEvent{
			SessionID: sessionID,
			Error:     e.Err.Error(),
		}
		return s.sendMessage(protocol.MsgTypeError, event)

	default:
		log.Warn().Type("event_type", ev).Msg("Unknown event type")
	}

	return nil
}

func (s *Server) sendMessage(msgType protocol.MessageType, payload interface{}) error {
	data, err := protocol.Encode(msgType, payload)
	if err != nil {
		return fmt.Errorf("failed to encode message: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	data = append(data, '\n')
	if _, err := s.out.Write(data); err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	return nil
}

func (s *Server) sendError(sessionID, errMsg string) {
	event := &protocol.ErrorEvent{
		SessionID: sessionID,
		Error:     errMsg,
	}
	s.sendMessage(protocol.MsgTypeError, event)
}

// serverAuthorizer implements core.Authorizer by proxying to client via protocol
type serverAuthorizer struct {
	server *Server
}

func (a *serverAuthorizer) Authorize(ctx context.Context, req core.ToolAuthRequest) (core.ToolAuthDecision, error) {
	// Generate correlation ID for this auth request
	corrID := uuid.New().String()

	// Create response channel
	respCh := make(chan bool, 1)
	a.server.mu.Lock()
	a.server.authPending[corrID] = respCh
	a.server.mu.Unlock()

	// Send auth request to client
	event := &protocol.AuthRequestEvent{
		SessionID: req.SessionID,
		CorrID:    corrID,
		Name:      req.ToolName,
		Preview:   req.Preview,
	}
	if err := a.server.sendMessage(protocol.MsgTypeAuthRequest, event); err != nil {
		a.server.mu.Lock()
		delete(a.server.authPending, corrID)
		a.server.mu.Unlock()
		return core.ToolAuthDecision{}, fmt.Errorf("failed to send auth request: %w", err)
	}

	// Wait for response or timeout
	select {
	case allowed := <-respCh:
		return core.ToolAuthDecision{
			Allowed: allowed,
		}, nil
	case <-ctx.Done():
		a.server.mu.Lock()
		delete(a.server.authPending, corrID)
		a.server.mu.Unlock()
		return core.ToolAuthDecision{
			Allowed: false,
			Reason:  "authorization cancelled",
		}, nil
	case <-time.After(30 * time.Second):
		a.server.mu.Lock()
		delete(a.server.authPending, corrID)
		a.server.mu.Unlock()
		return core.ToolAuthDecision{
			Allowed: false,
			Reason:  "authorization timeout",
		}, nil
	}
}
