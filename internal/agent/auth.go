package agent

import (
	"context"
	"log/slog"

	"github.com/midsbie/monke/internal/tools"
)

// ToolAuthStatus is the single source of truth.
type ToolAuthStatus uint8

const (
	ToolAuthUnknown ToolAuthStatus = iota // zero value; treat as bug
	ToolAuthApproved
	ToolAuthDeniedByUser
	ToolAuthDeniedPrepError // e.g. validation failed
)

func (s ToolAuthStatus) String() string {
	switch s {
	case ToolAuthApproved:
		return "approved"
	case ToolAuthDeniedByUser:
		return "denied_by_user"
	case ToolAuthDeniedPrepError:
		return "denied_prep_error"
	default:
		return "unknown"
	}
}

// LogValue implements slog.LogValuer for structured logging.
func (s ToolAuthStatus) LogValue() slog.Value {
	return slog.StringValue(s.String())
}

// AuthSource identifies where an authorization decision originated from.
// It is advisory metadata used for logging and UI behavior.
type AuthSource uint8

const (
	AuthSourceUnknown    AuthSource = iota
	AuthSourceUser                  // explicit user interaction (e.g. ACP prompt)
	AuthSourcePolicy                // configured policy (allow/deny) without prompting
	AuthSourceRemembered            // previously remembered user decision
)

func (s AuthSource) String() string {
	switch s {
	case AuthSourceUser:
		return "user"
	case AuthSourcePolicy:
		return "policy"
	case AuthSourceRemembered:
		return "remembered"
	default:
		return "unknown"
	}
}

// LogValue implements slog.LogValuer for structured logging.
func (s AuthSource) LogValue() slog.Value {
	return slog.StringValue(s.String())
}

type AuthorizationResult struct {
	Status ToolAuthStatus
	Err    error // non-nil only for *_Error statuses
	// Remember indicates the decision should be remembered for future calls
	// with the same subject (scope controlled by policy/orchestrator).
	Remember bool
	// Source describes where this decision came from.
	Source AuthSource
}

func (r AuthorizationResult) IsApproved() bool { return r.Status == ToolAuthApproved }
func (r AuthorizationResult) IsDenied() bool   { return !r.IsApproved() }

// LogValue implements slog.LogValuer for structured logging.
func (r AuthorizationResult) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.Any("status", r.Status),
	}
	if r.Err != nil {
		attrs = append(attrs, slog.Any("error", r.Err))
	}
	attrs = append(attrs, slog.Bool("remember", r.Remember))
	if r.Source != AuthSourceUnknown {
		attrs = append(attrs, slog.Any("source", r.Source))
	}
	return slog.GroupValue(attrs...)
}

// Authorizer defines the interface for tool authorization decisions
type Authorizer interface {
	Authorize(ctx context.Context, call *tools.Call) (AuthorizationResult, error)
}
