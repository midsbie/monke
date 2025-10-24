package agent

import (
	"context"

	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

// EventOut is the event output port used by the server adapter.
// It embeds the agent's publisher (write) and exposes a read side.
type EventOut interface {
	agent.EventPublisher
	Events() <-chan events.Event
}

type SessionFactory interface {
	Create(ctx context.Context, af AuthorizerFactory, ef EventOutFactory) (ServerSession, error)
}

type ServerSession interface {
	ID() string
	StartTurn(ctx context.Context, userText string) (Turn, error)
	Cancel()
	Close() error
}

// AuthorizerFactory produces a per-session Authorizer after the session ID is known.
// This keeps transport-specific construction (e.g., ACP client + sequencing) out of
// the app layer and avoids lazy initialization tricks.
type AuthorizerFactory interface {
	New(sessionID string) agent.Authorizer
}

// EventOutFactory produces a per-turn event stream bound to a context.
// The returned EventOut must close its Events() channel when ctx.Done().
type EventOutFactory interface {
	New(ctx context.Context) EventOut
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
