package client

import (
	"context"
	"log/slog"
	"time"

	acperrors "github.com/midsbie/monke/internal/adapters/acp/errors"
	"github.com/midsbie/monke/internal/events"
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
func (s *session) Prompt(ctx context.Context, text string) (types.StopReason, error) {
	// Emit lifecycle prelude immediately so UI reflects user action promptly
	if err := s.bus.Publish(events.NewTurnBegin()); err != nil {
		return types.StopReasonCancelled, err
	}
	if err := s.bus.Publish(events.NewUserText(text)); err != nil {
		return types.StopReasonCancelled, err
	}

	// Send prompt upstream
	blocks := []Block{TextBlock{Text: text}}
	sr, err := s.up.SendPrompt(ctx, blocks)

	// Establish an ordering fence: ensure all server-sourced events already enqueued on the bus
	// have been observed by the forwarder before we publish any local postamble (error, turn
	// end).
	barrierDone := make(chan struct{})
	if berr := s.bus.Publish(events.NewBarrier(barrierDone)); berr != nil {
		slog.Warn("Failed to publish barrier event; proceeding without fence", "error", berr)
	} else {
		select {
		case <-barrierDone:
		case <-ctx.Done():
			slog.Debug("Barrier wait cancelled by context")
		case <-time.After(250 * time.Millisecond):
			slog.Warn("Barrier wait timed out; proceeding without fence")
		}
	}

	// If upstream reported an error or an error stop reason, publish an error message to the
	// transcript for user visibility.
	if err != nil || sr == types.StopReasonError {
		summary := "An error occurred"
		detail := ""
		context := map[string]string(nil)
		code := events.ErrorCodeUnknown
		source := events.ErrorSourceUpstream
		if err != nil {
			// Prefer structured error details when available.
			if dto, ok := err.(*acperrors.ErrorDTO); ok {
				if dto.Code != "" {
					code = events.ErrorCode(dto.Code)
				}
				if dto.Source != "" {
					source = events.ErrorSource(dto.Source)
				}
				if dto.Summary != "" {
					summary = dto.Summary
				} else {
					summary = dto.Error()
				}
				detail = dto.Detail
				if len(dto.Context) > 0 {
					context = make(map[string]string, len(dto.Context))
					for k, v := range dto.Context {
						context[k] = v
					}
				}
			} else {
				summary = err.Error()
			}
		}
		if perr := s.bus.Publish(events.NewError(code, source, summary, detail, context)); perr != nil {
			slog.Warn("Failed to publish Error event", "error", perr)
		}
		// Normalize stop reason when error path
		if sr != types.StopReasonCancelled {
			sr = types.StopReasonError
		}
	}

	// Publish TurnEnd as the final local lifecycle event.
	if e := s.bus.Publish(events.NewTurnEnd(sr)); e != nil {
		slog.Warn("Failed to publish TurnEnd event", "error", e)
	}

	return sr, err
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
