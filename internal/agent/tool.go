package agent

// ToolAuthStatus is the single source of truth.
type ToolAuthStatus uint8

const (
	ToolAuthUnknown ToolAuthStatus = iota // zero value; treat as bug
	ToolAuthApproved
	ToolAuthInternalApproved
	ToolAuthDeniedByUser
	ToolAuthDeniedPrepError // e.g., preview/validation failed
)

func (s ToolAuthStatus) String() string {
	switch s {
	case ToolAuthApproved:
		return "approved"
	case ToolAuthInternalApproved:
		return "internal_tool_approved"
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
}

func (r AuthorizationResult) IsApproved() bool {
	return r.Status == ToolAuthApproved || r.Status == ToolAuthInternalApproved
}

func (r AuthorizationResult) IsDenied() bool {
	return !r.IsApproved()
}
