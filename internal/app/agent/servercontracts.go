package agent

import (
	"context"

	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

type SessionFactory interface {
	Create(ctx context.Context, auth agent.Authorizer) (ServerSession, error)
}

type ServerSession interface {
	ID() string
	StartTurn(ctx context.Context, userText string) (Turn, error)
	Cancel()
	Close() error
}

type Turn interface {
	Events() <-chan events.Event
	Cancel()
	Wait() TurnResult
}

type TurnResult struct {
	StopReason types.StopReason
	Usage      types.TokenUsage
	Err        error
}
