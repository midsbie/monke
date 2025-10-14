package acpclient

import (
	"context"
	"fmt"
	"time"

	"github.com/coder/acp-go-sdk"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/mappings"
	"github.com/midsbie/monke/pkg/acp/client"
)

var _ client.Session = (*ClientSessionAdapter)(nil)

// ClientSessionAdapter adapts an ACP client session to the protocol-side client.Session interface.
// It translates ACP protocol calls to application-layer operations and vice versa.
type ClientSessionAdapter struct {
	id   string
	tr   client.Transport
	sess appclient.ClientSession
	bus  appclient.EventBus
}

// NewClientSessionAdapter constructs a ClientSessionAdapter with a Gateway-wrapped app session.
func NewClientSessionAdapter(id string, tr client.Transport, fs appclient.FS) *ClientSessionAdapter {
	gw := NewGateway(id, tr)
	sess := appclient.NewSession(id, gw, fs)
	return &ClientSessionAdapter{
		id:   id,
		tr:   tr,
		sess: sess,
		bus:  sess.Bus(),
	}
}

func (s *ClientSessionAdapter) ID() string {
	return s.id
}

func (s *ClientSessionAdapter) ReadTextFile(ctx context.Context, params acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, ErrNotImplemented
}

func (s *ClientSessionAdapter) WriteTextFile(ctx context.Context, params acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, ErrNotImplemented
}

func (s *ClientSessionAdapter) RequestPermission(ctx context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	callID := string(params.ToolCall.ToolCallId)
	name := extractToolName(params.ToolCall)
	preview := extractPreview(params.ToolCall)

	ev := events.ToolAuthRequestEvent{
		At:      time.Now(),
		Round:   0, // TODO: track round properly if needed
		CallID:  callID,
		Name:    name,
		Preview: preview,
	}
	if err := s.bus.Publish(ev); err != nil {
		return acp.RequestPermissionResponse{}, fmt.Errorf("failed to publish auth request: %w", err)
	}

	// Begin authorization and wait for response
	respCh, cancel := s.sess.Auth().Begin(callID, name, preview)
	defer cancel()

	select {
	case allow, ok := <-respCh:
		if !ok {
			return acp.RequestPermissionResponse{}, fmt.Errorf("authorization cancelled")
		}

		var outcome acp.RequestPermissionOutcome
		if allow {
			outcome = acp.NewRequestPermissionOutcomeSelected("approve")
		} else {
			outcome = acp.NewRequestPermissionOutcomeSelected("deny")
		}

		return acp.RequestPermissionResponse{Outcome: outcome}, nil

	case <-ctx.Done():
		return acp.RequestPermissionResponse{}, ctx.Err()
	}
}

func extractToolName(toolCall acp.ToolCallUpdate) string {
	// If Title is provided, use it
	if toolCall.Title != nil && *toolCall.Title != "" {
		return *toolCall.Title
	}

	// Otherwise use the tool call ID as fallback
	return string(toolCall.ToolCallId)
}

func extractPreview(toolCall acp.ToolCallUpdate) string {
	// If Title is provided, use it as preview
	if toolCall.Title != nil && *toolCall.Title != "" {
		return *toolCall.Title
	}

	// Try to extract text from Content blocks
	if len(toolCall.Content) > 0 {
		for _, content := range toolCall.Content {
			if content.Content != nil && content.Content.Content.Text != nil {
				return content.Content.Content.Text.Text
			}
		}
	}

	// Fallback to tool call ID
	return string(toolCall.ToolCallId)
}

func (s *ClientSessionAdapter) SessionUpdate(ctx context.Context, params acp.SessionNotification) error {
	events := mappings.ACPNotificationToAgentEvents(params)
	if len(events) == 0 {
		return nil
	}

	for _, ev := range events {
		s.bus.Publish(ev)
	}

	return nil
}

func (s *ClientSessionAdapter) CreateTerminal(ctx context.Context, params acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, ErrNotImplemented
}

func (s *ClientSessionAdapter) KillTerminalCommand(ctx context.Context, params acp.KillTerminalCommandRequest) (acp.KillTerminalCommandResponse, error) {
	return acp.KillTerminalCommandResponse{}, ErrNotImplemented
}

func (s *ClientSessionAdapter) TerminalOutput(ctx context.Context, params acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, ErrNotImplemented
}

func (s *ClientSessionAdapter) ReleaseTerminal(ctx context.Context, params acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, ErrNotImplemented
}

func (s *ClientSessionAdapter) WaitForTerminalExit(ctx context.Context, params acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, ErrNotImplemented
}

func (s *ClientSessionAdapter) Close() error {
	return s.sess.Close()
}

func (s *ClientSessionAdapter) AppSession() appclient.ClientSession {
	return s.sess
}
