package client

import (
	"context"

	acp "github.com/coder/acp-go-sdk"
)

// transport adapts acp.ClientSideConnection to the local Transport interface.
type transport struct {
	conn *acp.ClientSideConnection
}

func newTransport(conn *acp.ClientSideConnection) Transport { return &transport{conn: conn} }

func (t *transport) Authenticate(ctx context.Context, params acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return t.conn.Authenticate(ctx, params)
}

func (t *transport) Initialize(ctx context.Context, params acp.InitializeRequest) (acp.InitializeResponse, error) {
	return t.conn.Initialize(ctx, params)
}

func (t *transport) Cancel(ctx context.Context, params acp.CancelNotification) error {
	return t.conn.Cancel(ctx, params)
}

func (t *transport) LoadSession(ctx context.Context, params acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	return t.conn.LoadSession(ctx, params)
}

func (t *transport) NewSession(ctx context.Context, params acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	return t.conn.NewSession(ctx, params)
}

func (t *transport) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	return t.conn.Prompt(ctx, params)
}

func (t *transport) SetSessionMode(ctx context.Context, params acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return t.conn.SetSessionMode(ctx, params)
}

func (t *transport) SetSessionModel(ctx context.Context, params acp.SetSessionModelRequest) (acp.SetSessionModelResponse, error) {
	return t.conn.SetSessionModel(ctx, params)
}
