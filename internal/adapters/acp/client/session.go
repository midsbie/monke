package acpclient

import (
	"context"
	"fmt"
	"log/slog"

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
}

// NewClientSessionAdapter constructs a ClientSessionAdapter with a Gateway-wrapped app session.
func NewClientSessionAdapter(id string, tr client.Transport, fs appclient.FS) *ClientSessionAdapter {
	gw := NewGateway(id, tr)
	sess := appclient.NewSession(id, gw, fs)
	return &ClientSessionAdapter{
		id:   id,
		tr:   tr,
		sess: sess,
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
	permissionText := mappings.ExtractToolCallTextContent(params.ToolCall.Content)

	if err := s.sess.Bus().Publish(events.NewToolAuthRequest(callID, name, permissionText)); err != nil {
		return acp.RequestPermissionResponse{}, fmt.Errorf("failed to publish auth request: %w", err)
	}

	// Begin authorization and wait for response
	respCh, cancel := s.sess.Auth().Begin(callID, name)
	defer cancel()

	select {
	case decision, ok := <-respCh:
		if !ok {
			return acp.RequestPermissionResponse{}, fmt.Errorf("authorization cancelled")
		}

		outcome := func() acp.RequestPermissionOutcome {
			if decision.Allow {
				if decision.Remember {
					return acp.NewRequestPermissionOutcomeSelected(findPermissionOptionID(params.Options, acp.PermissionOptionKindAllowAlways))
				}
				return acp.NewRequestPermissionOutcomeSelected(findPermissionOptionID(params.Options, acp.PermissionOptionKindAllowOnce))
			}
			return acp.NewRequestPermissionOutcomeSelected(findPermissionOptionID(params.Options, acp.PermissionOptionKindRejectOnce))
		}()
		return acp.RequestPermissionResponse{Outcome: outcome}, nil

	case <-ctx.Done():
		return acp.RequestPermissionResponse{}, ctx.Err()
	}
}

func (s *ClientSessionAdapter) SessionUpdate(ctx context.Context, params acp.SessionNotification) error {
	slog.Debug("ACP SessionUpdate received",
		"session_id", s.id,
		"update_type", fmt.Sprintf("%T", params.Update),
		"meta_type", fmt.Sprintf("%T", params.Meta))

	evs := mappings.ACPNotificationToAgentEvents(params)
	for _, ev := range evs {
		_ = s.sess.Bus().Publish(ev)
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

func (s *ClientSessionAdapter) AppSession() appclient.ClientSession { return s.sess }

func extractToolName(tc acp.ToolCallUpdate) string {
	// If Title is provided, use it
	if tc.Title != nil && *tc.Title != "" {
		return *tc.Title
	}

	// Otherwise use the tool call ID as fallback
	return string(tc.ToolCallId)
}

func findPermissionOptionID(options []acp.PermissionOption, kind acp.PermissionOptionKind) acp.PermissionOptionId {
	for _, o := range options {
		if o.Kind == kind {
			return o.OptionId
		}
	}

	return ""
}
