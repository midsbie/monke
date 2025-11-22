package client

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"strings"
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
	slog.Debug("Upstream prompt result",
		"session_id", s.id,
		"stop_reason", sr,
		"err", err)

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
		// Treat local prompt context cancellation as a cancelled turn rather than an error,
		// regardless of how the upstream surface the error.
		if ctxErr := ctx.Err(); ctxErr != nil {
			slog.Debug("Prompt context cancelled; normalizing to cancelled stop reason",
				"session_id", s.id,
				"ctx_err", ctxErr,
				"upstream_stop_reason", sr,
				"upstream_err", err)

			if sr == types.StopReasonNone || sr == types.StopReasonError {
				sr = types.StopReasonCancelled
			}

			// Suppress upstream error at the app layer; from the user's perspective this is a
			// cancelled turn, not a failure.
			err = nil
		} else {
			ev := resolveUpstreamError(err)
			if perr := s.bus.Publish(ev); perr != nil {
				slog.Warn("Failed to publish Error event", "error", perr)
			}

			// Normalize stop reason when error path
			if sr != types.StopReasonCancelled {
				sr = types.StopReasonError
			}
		}
	}

	slog.Debug("Classified prompt result",
		"session_id", s.id,
		"final_stop_reason", sr,
		"err", err)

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

func resolveUpstreamError(err error) events.ErrorEvent {
	summary := "An upstream error occurred"
	detail := ""
	context := map[string]string(nil)
	code := events.ErrorCodeUnknown
	source := events.ErrorSourceUpstream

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
			maps.Copy(context, dto.Context)
		}
	} else {
		// For non-DTO upstream errors, derive a concise, user-friendly
		// summary and move the raw error string into detail.
		summary, detail, context = summarizeUpstreamError(err)
	}

	return events.NewError(code, source, summary, detail, context)
}

// summarizeUpstreamError produces a user-friendly summary and detail for raw upstream errors that
// do not arrive as structured ErrorDTO values.  It is deliberately defensive: when given a non-JSON
// error string it treats it as detail; when given a JSON object resembling a JSON-RPC error
// (code/message/data) it extracts those fields into a concise summary and optional detail.
func summarizeUpstreamError(err error) (summary string, detail string, context map[string]string) {
	const defaultSummary = "An upstream error occurred"

	if err == nil {
		return defaultSummary, "", nil
	}

	raw := strings.TrimSpace(err.Error())
	if raw == "" {
		return defaultSummary, "", nil
	}

	// Attempt to parse a JSON-RPC-style error payload: {"code": ..., "message": "...", "data": ...}
	type jsonRPCError struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data,omitempty"`
	}

	var body jsonRPCError
	if json.Unmarshal([]byte(raw), &body) != nil {
		// Not JSON; expose the raw string as detail under a generic summary.
		return defaultSummary, raw, nil
	}

	summary = defaultSummary
	if body.Message != "" {
		if body.Code != 0 {
			summary = fmt.Sprintf("Upstream error (code %d): %s", body.Code, body.Message)
		} else {
			summary = fmt.Sprintf("Upstream error: %s", body.Message)
		}
	} else if body.Code != 0 {
		summary = fmt.Sprintf("Upstream error (code %d)", body.Code)
	}

	// Try to mine a more specific explanation from the "data" field when present.
	if len(body.Data) > 0 {
		var data map[string]any
		if json.Unmarshal(body.Data, &data) == nil {
			if msg, ok := data["error"].(string); ok && msg != "" {
				detail = msg
			} else if msg, ok := data["message"].(string); ok && msg != "" {
				detail = msg
			}
		}
	}

	if detail == "" {
		detail = raw
	}

	return summary, detail, nil
}
