package acpclient

import (
	"context"
	"fmt"
	"io"

	acp "github.com/coder/acp-go-sdk"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/pkg/acp/client"
)

// ClientConnection is the adapter-layer connection that wraps the protocol-layer
// client.ClientConnection and provides application-facing methods.
// This establishes proper layering: UI -> adapter -> protocol.
type ClientConnection struct {
	conn *client.ClientConnection
}

// NewClientConnection creates an adapter ClientConnection wrapping a protocol connection.
func NewClientConnection(in io.Writer, out io.Reader, store client.SessionStore) *ClientConnection {
	conn := client.NewClientConnection(in, out, store)
	return &ClientConnection{conn: conn}
}

// Start initializes and authenticates the underlying protocol connection.
func (c *ClientConnection) Start(ctx context.Context) error {
	return c.conn.Start(ctx)
}

// Close closes the connection and all sessions.
func (c *ClientConnection) Close() error {
	return c.conn.Close()
}

// NewSession creates a new session and returns the application-layer session.
// This is where the adapter performs protocol to app translation.
func (c *ClientConnection) NewSession(ctx context.Context, req acp.NewSessionRequest) (appclient.ClientSession, error) {
	// Call protocol-layer NewSession (returns protocol Session)
	protocolSession, err := c.conn.NewSession(ctx, req)
	if err != nil {
		return nil, err
	}

	// Extract app session from the ClientSessionAdapter.
	// The adapter wraps both protocol and app layers, so this extraction
	// is the proper place to bridge between them.
	type appSessionGetter interface {
		AppSession() appclient.ClientSession
	}
	if asg, ok := protocolSession.(appSessionGetter); ok {
		return asg.AppSession(), nil
	}

	return nil, fmt.Errorf("protocol session does not expose app session (got %T)", protocolSession)
}
