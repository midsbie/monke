package stdio

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/midsbie/monke/pkg/protocol"
	"github.com/rs/zerolog/log"
)

// ClientEvent represents events from the server
type ClientEvent interface {
	isClientEvent()
}

// Client event types that mirror protocol events
type (
	AssistantChunkEvent struct {
		Text string
	}
	AssistantDoneEvent struct {
	}
	ToolStartEvent struct {
		CorrID, Name, Preview string
	}
	ToolEndEvent struct {
		CorrID        string
		Name, Summary string
		Ms            int64
		Metrics       map[string]int
	}
	UsageEvent struct {
		In, Out, Cached int
	}
	TerminatedEvent struct {
		Status string
	}
	ErrorEvent struct {
		Err error
	}
	AuthRequestEvent struct {
		CorrID  string
		Name    string
		Preview string
	}
)

func (AssistantChunkEvent) isClientEvent() {}
func (AssistantDoneEvent) isClientEvent()  {}
func (ToolStartEvent) isClientEvent()      {}
func (ToolEndEvent) isClientEvent()        {}
func (UsageEvent) isClientEvent()          {}
func (TerminatedEvent) isClientEvent()     {}
func (ErrorEvent) isClientEvent()          {}
func (AuthRequestEvent) isClientEvent()    {}

// Client provides a high-level interface to the stdio protocol
type Client struct {
	in        io.Reader
	out       io.Writer
	sessionID string
	events    chan ClientEvent
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	closed    bool
}

// NewClient creates a new stdio client
func NewClient(in io.Reader, out io.Writer) *Client {
	ctx, cancel := context.WithCancel(context.Background())
	return &Client{
		in:     in,
		out:    out,
		events: make(chan ClientEvent, 16),
		ctx:    ctx,
		cancel: cancel,
	}
}

// Start initializes the client and creates a session
func (c *Client) Start(maxRounds int, timeout time.Duration) error {
	// Start message reader goroutine
	go c.readMessages()

	// Create session
	req := &protocol.CreateSessionRequest{
		MaxRounds: maxRounds,
		TimeoutMs: timeout.Milliseconds(),
	}

	if err := c.sendMessage(protocol.MsgTypeCreateSession, req); err != nil {
		return fmt.Errorf("failed to send create session: %w", err)
	}

	// Session ID will be set when the response is received by the message reader
	// For now, we assume the session will be created successfully
	return nil
}

// SendUserMessage sends a user message to the session
func (c *Client) SendUserMessage(text string) error {
	c.mu.Lock()
	if c.sessionID == "" {
		c.mu.Unlock()
		return fmt.Errorf("no active session")
	}
	sessionID := c.sessionID
	c.mu.Unlock()

	req := &protocol.SendUserMessageRequest{
		SessionID: sessionID,
		Text:      text,
	}

	return c.sendMessage(protocol.MsgTypeSendUserMessage, req)
}

// AuthorizeTool responds to an authorization request
func (c *Client) AuthorizeTool(corrID string, allowed bool) error {
	c.mu.Lock()
	if c.sessionID == "" {
		c.mu.Unlock()
		return fmt.Errorf("no active session")
	}
	sessionID := c.sessionID
	c.mu.Unlock()

	req := &protocol.AuthorizeToolRequest{
		SessionID: sessionID,
		CorrID:    corrID,
		Allowed:   allowed,
	}

	return c.sendMessage(protocol.MsgTypeAuthorizeTool, req)
}

// Events returns the event channel
func (c *Client) Events() <-chan ClientEvent {
	return c.events
}

// Close closes the client
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true

	if c.sessionID != "" {
		sessionID := c.sessionID
		c.mu.Unlock()

		req := &protocol.CloseSessionRequest{
			SessionID: sessionID,
		}
		c.sendMessage(protocol.MsgTypeCloseSession, req)
	} else {
		c.mu.Unlock()
	}

	c.cancel()
	close(c.events)

	return nil
}

func (c *Client) sendMessage(msgType protocol.MessageType, payload any) error {
	data, err := protocol.Encode(msgType, payload)
	if err != nil {
		return fmt.Errorf("failed to encode message: %w", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	data = append(data, '\n')
	if _, err := c.out.Write(data); err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	return nil
}

func (c *Client) readMessages() {
	scanner := bufio.NewScanner(c.in)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		if err := c.handleMessage(line); err != nil {
			log.Error().Err(err).Msg("Failed to handle message")
			c.events <- ErrorEvent{Err: err}
		}
	}

	if err := scanner.Err(); err != nil {
		log.Error().Err(err).Msg("Scanner error")
		c.events <- ErrorEvent{Err: err}
	}
}

func (c *Client) handleMessage(data []byte) error {
	msgType, payload, err := protocol.Decode(data)
	if err != nil {
		return fmt.Errorf("failed to decode message: %w", err)
	}

	switch msgType {
	case protocol.MsgTypeSessionCreated:
		// Handle create session response
		resp := payload.(*protocol.CreateSessionResponse)
		c.mu.Lock()
		c.sessionID = resp.SessionID
		c.mu.Unlock()
		log.Info().Str("session_id", resp.SessionID).Msg("Session created")
		return nil

	case protocol.MsgTypeAssistantChunk:
		ev := payload.(*protocol.AssistantChunkEvent)
		c.events <- AssistantChunkEvent{Text: ev.Text}

	case protocol.MsgTypeAssistantDone:
		c.events <- AssistantDoneEvent{}

	case protocol.MsgTypeToolStart:
		ev := payload.(*protocol.ToolStartEvent)
		c.events <- ToolStartEvent{CorrID: ev.CorrID, Name: ev.Name, Preview: ev.Preview}

	case protocol.MsgTypeToolEnd:
		ev := payload.(*protocol.ToolEndEvent)
		c.events <- ToolEndEvent{
			CorrID:  ev.CorrID,
			Name:    ev.Name,
			Summary: ev.Summary,
			Ms:      ev.Ms,
			Metrics: ev.Metrics,
		}

	case protocol.MsgTypeUsage:
		ev := payload.(*protocol.UsageEvent)
		c.events <- UsageEvent{In: ev.In, Out: ev.Out, Cached: ev.Cached}

	case protocol.MsgTypeTerminated:
		ev := payload.(*protocol.TerminatedEvent)
		c.events <- TerminatedEvent{Status: ev.Status}

	case protocol.MsgTypeError:
		ev := payload.(*protocol.ErrorEvent)
		c.events <- ErrorEvent{Err: fmt.Errorf("%s", ev.Error)}

	case protocol.MsgTypeAuthRequest:
		ev := payload.(*protocol.AuthRequestEvent)
		c.events <- AuthRequestEvent{
			CorrID:  ev.CorrID,
			Name:    ev.Name,
			Preview: ev.Preview,
		}

	default:
		log.Warn().Str("type", string(msgType)).Msg("Unknown message type")
	}

	return nil
}
