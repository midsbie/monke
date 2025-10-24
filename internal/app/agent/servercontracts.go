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
	Create(ctx context.Context, auth agent.Authorizer) (ServerSession, error)
}

type ServerSession interface {
	ID() string
	StartTurn(ctx context.Context, userText string, out EventOut) (Turn, error)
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
