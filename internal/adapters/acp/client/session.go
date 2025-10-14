package acpclient

import (
	"context"

	"github.com/coder/acp-go-sdk"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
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
	return acp.RequestPermissionResponse{}, ErrNotImplemented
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
