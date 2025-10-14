package client

import (
	"context"
	"fmt"

	acp "github.com/coder/acp-go-sdk"
)

type handler struct {
	store SessionStore
}

// withClient returns the acp.Client implementation for a given session id.
func (ch *handler) withClient(sessionID acp.SessionId) (acp.Client, error) {
	s, ok := ch.store.Get(sessionID)
	if !ok || s == nil {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	return s, nil
}

func (ch *handler) ReadTextFile(ctx context.Context, params acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return acp.ReadTextFileResponse{}, err
	}
	return s.ReadTextFile(ctx, params)
}

func (ch *handler) WriteTextFile(ctx context.Context, params acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return acp.WriteTextFileResponse{}, err
	}
	return s.WriteTextFile(ctx, params)
}

func (ch *handler) RequestPermission(ctx context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return acp.RequestPermissionResponse{}, err
	}
	return s.RequestPermission(ctx, params)
}

func (ch *handler) SessionUpdate(ctx context.Context, params acp.SessionNotification) error {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return err
	}
	return s.SessionUpdate(ctx, params)
}

func (ch *handler) CreateTerminal(ctx context.Context, params acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return acp.CreateTerminalResponse{}, err
	}
	return s.CreateTerminal(ctx, params)
}

func (ch *handler) KillTerminalCommand(ctx context.Context, params acp.KillTerminalCommandRequest) (acp.KillTerminalCommandResponse, error) {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return acp.KillTerminalCommandResponse{}, err
	}
	return s.KillTerminalCommand(ctx, params)
}

func (ch *handler) TerminalOutput(ctx context.Context, params acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return acp.TerminalOutputResponse{}, err
	}
	return s.TerminalOutput(ctx, params)
}

func (ch *handler) ReleaseTerminal(ctx context.Context, params acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return acp.ReleaseTerminalResponse{}, err
	}
	return s.ReleaseTerminal(ctx, params)
}

func (ch *handler) WaitForTerminalExit(ctx context.Context, params acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	s, err := ch.withClient(params.SessionId)
	if err != nil {
		return acp.WaitForTerminalExitResponse{}, err
	}
	return s.WaitForTerminalExit(ctx, params)
}
