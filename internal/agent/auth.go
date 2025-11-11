package agent

import (
	"context"

	"github.com/midsbie/monke/internal/tools"
)

// ToolAuthStatus is the single source of truth.
type ToolAuthStatus uint8

const (
	ToolAuthUnknown ToolAuthStatus = iota // zero value; treat as bug
	ToolAuthApproved
	ToolAuthDeniedByUser
	ToolAuthDeniedPrepError // e.g., preview/validation failed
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

type AuthorizationResult struct {
	Status ToolAuthStatus
	Reason string // human-readable, for logs/UI
	Err    error  // non-nil only for *_Error statuses
	// Remember indicates the decision should be remembered for future calls
	// with the same subject (scope controlled by policy/orchestrator).
	Remember bool
}

func (r AuthorizationResult) IsApproved() bool { return r.Status == ToolAuthApproved }
func (r AuthorizationResult) IsDenied() bool   { return !r.IsApproved() }

// Authorizer defines the interface for tool authorization decisions
type Authorizer interface {
	Authorize(ctx context.Context, call *tools.Call, preview string) (AuthorizationResult, error)
}
