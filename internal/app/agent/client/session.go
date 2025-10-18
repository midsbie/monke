package client

import (
	"context"

	"github.com/midsbie/monke/internal/types"
)

// session implements ClientSession and AppSession. This lives in the application layer
// and orchestrates prompting and per-session ports. It depends only on the Upstream
// interface for transport interactions, making it completely protocol-agnostic.
type session struct {
	id string

	up  Upstream
	fs  FS
	bus EventBus

	filesPort FilesPort
	authPort  AuthPort
	termPort  TerminalPort
}

// NewSession constructs a new application session with default ports.
// The upstream parameter provides the transport boundary (protocol-agnostic).
func NewSession(id string, up Upstream, fs FS) ClientSession {
	filesPort := newFilesPort(fs)
	authPort := newAuthPort()
	termPort := newTerminalPort()

	return &session{
		id:        id,
		up:        up,
		fs:        fs,
		bus:       newEventBus(16),
		filesPort: filesPort,
		authPort:  authPort,
		termPort:  termPort,
	}
}

func (s *session) ID() string { return s.id }

// Prompt sends a text prompt via the upstream interface using app-native types.
// For backward compatibility, it returns types.Status (mapped from StopCode).
func (s *session) Prompt(ctx context.Context, text string) (types.StopReason, error) {
	blocks := []Block{TextBlock{Text: text}}

	sr, err := s.up.SendPrompt(ctx, blocks)
	if err != nil {
		return types.StopReasonCancelled, err
	}

	return sr, nil
}

// Cancel requests cancellation of the current turn via the upstream interface.
func (s *session) Cancel(ctx context.Context) error {
	return s.up.Cancel(ctx)
}

func (s *session) Close() error {
	// Close event bus first to stop goroutines cleanly
	if s.bus != nil {
		s.bus.Close()
	}
	// Ports (Files/Auth/Terminal) have no resources to clean up currently
	return nil
}

func (s *session) Bus() EventBus          { return s.bus }
func (s *session) Files() FilesPort       { return s.filesPort }
func (s *session) Auth() AuthPort         { return s.authPort }
func (s *session) Terminal() TerminalPort { return s.termPort }
