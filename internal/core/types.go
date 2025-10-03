package core

import (
	"context"
	"time"

	"github.com/midsbie/monke/internal/agent"
)

// Event is the interface for all session events
// We re-export agent events to maintain compatibility
type Event = agent.Event

// Re-export specific event types for convenience
type (
	AssistantMessageEvent = agent.AssistantMessageEvent
	ToolCallStartEvent    = agent.ToolCallStartEvent
	ToolResultEvent       = agent.ToolResultEvent
	UsageUpdateEvent      = agent.UsageUpdateEvent
	TerminatedEvent       = agent.TerminatedEvent
	ErrorEvent            = agent.ErrorEvent
)

// SessionConfig holds configuration for a new session
type SessionConfig struct {
	MaxRounds int
	Timeout   time.Duration
}

// Session represents an active conversation session
type Session interface {
	// ID returns the unique session identifier
	ID() string

	// SendUserMessage sends a user message and triggers agent processing
	SendUserMessage(ctx context.Context, text string) error

	// Events returns a read-only channel of session events
	Events() <-chan Event

	// Close terminates the session and releases resources
	Close() error
}

// Authorizer defines the interface for tool authorization decisions
type Authorizer interface {
	// Authorize requests permission to execute a tool
	// Returns authorization result or error if authorization cannot be determined
	Authorize(ctx context.Context, req ToolAuthRequest) (ToolAuthDecision, error)
}

// ToolAuthRequest contains information about a tool requiring authorization
type ToolAuthRequest struct {
	SessionID string
	ToolName  string
	Preview   string
}

// ToolAuthDecision represents the result of an authorization request
type ToolAuthDecision struct {
	Allowed bool
	Reason  string
}

// Engine is the main interface for creating and managing sessions
type Engine interface {
	// StartSession creates a new conversation session
	StartSession(ctx context.Context, cfg SessionConfig, auth Authorizer) (Session, error)
}
