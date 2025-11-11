package client

import (
	"context"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

// Block is an app-native prompt content block (no ACP dependency)
type Block interface{ isBlock() }

// TextBlock represents a text content block
type TextBlock struct{ Text string }

func (TextBlock) isBlock() {}

// ResourceLinkBlock represents a resource link (optional, for future use)
type ResourceLinkBlock struct{ URI string }

func (ResourceLinkBlock) isBlock() {}

// Upstream is the ONLY app↔transport boundary for prompts/session control.
// This interface isolates the application layer from ACP protocol details.
type Upstream interface {
	SendPrompt(ctx context.Context, blocks []Block) (types.StopReason, error)
	Cancel(ctx context.Context) error
	SetMode(ctx context.Context, mode string) error
	SetModel(ctx context.Context, model string) error
}

// ClientSession is the app-facing session interface.
type ClientSession interface {
	ID() string
	Prompt(ctx context.Context, text string) (types.StopReason, error)
	Cancel(ctx context.Context) error
	Close() error

	Bus() EventBus
	Files() FilesPort
	Auth() AuthPort
	Terminal() TerminalPort
}

// EventBus provides a bounded, backpressured event stream per session.
type EventBus interface {
	Publish(ev events.Event) error
	C() <-chan events.Event
	Close()
}

// FilesPort exposes workspace-guarded file operations.
type FilesPort interface {
	Read(ctx context.Context, path string) ([]byte, error)
	Write(ctx context.Context, path string, data []byte) error
}

// AuthorizationDecision captures a user's decision for a tool call.
type AuthorizationDecision struct {
	Allow    bool
	Remember bool
}

// AuthPort coordinates tool authorization prompts.
type AuthPort interface {
	Begin(callID, name, preview string) (<-chan AuthorizationDecision, func())
	Respond(callID string, d AuthorizationDecision) bool
}

// FS is the lower-level file system dependency for FilesPort.
type FS interface {
	Read(ctx context.Context, path string) ([]byte, error)
	Write(ctx context.Context, path string, data []byte) error
}

// TerminalPort exposes terminal/session lifecycle.
type TerminalPort interface {
	Create(ctx context.Context, cols, rows int) (string, error)
	Output(ctx context.Context, termID string, data []byte) error
	KillCommand(ctx context.Context, termID string) error
	Release(ctx context.Context, termID string) error
	WaitExit(ctx context.Context, termID string) (int, error)
}
