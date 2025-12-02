package agent

import (
	"context"

	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

type SessionFactory interface {
	Create(ctx context.Context, af AuthorizerFactory) (ServerSession, error)
}

type ServerSession interface {
	ID() string
	StartTurn(userText string) (Turn, error)
	Cancel()
	Close() error
}

// AuthorizerFactory produces a per-session Authorizer after the session ID is known.
// This keeps transport-specific construction (e.g., ACP client + sequencing) out of
// the app layer and avoids lazy initialization tricks.
type AuthorizerFactory interface {
	New(sessionID string) agent.Authorizer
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
