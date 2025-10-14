package server

import (
	"context"

	acp "github.com/coder/acp-go-sdk"
)

type ACPSession interface {
	ID() string
	Prompt(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error)
	Cancel()
	Close() error

	SetMode(ctx context.Context, req acp.SetSessionModeRequest) error
	SetModel(ctx context.Context, req acp.SetSessionModelRequest) error
}

type ACPSessionStore interface {
	Create(ctx context.Context, conn acp.Client, req acp.NewSessionRequest) (ACPSession, error)
	Get(id string) (ACPSession, bool)
	Delete(id string) bool
	CloseAll()
}
