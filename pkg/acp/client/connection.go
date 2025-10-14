package client

import (
	"context"
	"io"

	acp "github.com/coder/acp-go-sdk"
)

type Transport interface {
	Authenticate(ctx context.Context, params acp.AuthenticateRequest) (acp.AuthenticateResponse, error)
	Initialize(ctx context.Context, params acp.InitializeRequest) (acp.InitializeResponse, error)
	Cancel(ctx context.Context, params acp.CancelNotification) error
	LoadSession(ctx context.Context, params acp.LoadSessionRequest) (acp.LoadSessionResponse, error)
	NewSession(ctx context.Context, params acp.NewSessionRequest) (acp.NewSessionResponse, error)
	Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error)
	SetSessionMode(ctx context.Context, params acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error)
	SetSessionModel(ctx context.Context, params acp.SetSessionModelRequest) (acp.SetSessionModelResponse, error)
}

type ClientConnection struct {
	conn  *acp.ClientSideConnection
	tr    Transport
	store SessionStore
}

func NewClientConnection(
	in io.Writer, out io.Reader, store SessionStore,
) *ClientConnection {
	handler := &handler{store: store}
	conn := acp.NewClientSideConnection(handler, in, out)
	return &ClientConnection{conn: conn, tr: newTransport(conn), store: store}
}

func (c *ClientConnection) Start(ctx context.Context) error {
	if _, err := c.tr.Initialize(ctx, acp.InitializeRequest{}); err != nil {
		return err
	}
	return nil
}

func (c *ClientConnection) Close() error {
	if err := c.store.Close(); err != nil {
		return err
	}

	// Underlying ACP connection has no explicit Close; rely on peer disconnect or explicit
	// STDIO pipe closure.
	return nil
}

func (c *ClientConnection) NewSession(ctx context.Context, req acp.NewSessionRequest) (Session, error) {
	resp, err := c.tr.NewSession(ctx, req)
	if err != nil {
		return nil, err
	}

	session, err := c.store.Create(c.tr, resp)
	if err != nil {
		return nil, err
	}

	return session, nil
}
