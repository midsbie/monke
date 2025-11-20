package agent

import (
	"fmt"
	"maps"

	acperrors "github.com/midsbie/monke/internal/adapters/acp/errors"
	"github.com/midsbie/monke/internal/events"
)

// AgentError is a structured error type for agent-related failures.
// It supports serialization to ErrorDTO for transport across protocol boundaries.
type AgentError struct {
	Code    events.ErrorCode   `json:"code"`   // Machine-readable code
	Source  events.ErrorSource `json:"source"` // Origin of the error
	Summary string             `json:"summary"`
	Detail  string             `json:"detail"`
	Cause   error              `json:"-"` // Underlying Go error (not serialized)
	Context map[string]string  `json:"context,omitempty"`
}

func (e *AgentError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Summary, e.Cause)
	}
	if e.Summary != "" {
		return e.Summary
	}
	return string(e.Code)
}

func (e *AgentError) Unwrap() error {
	return e.Cause
}

// ToDTO converts AgentError to a wire-safe ErrorDTO for ACP transport.
func (e *AgentError) ToDTO() *acperrors.ErrorDTO {
	dto := &acperrors.ErrorDTO{
		Code:    string(e.Code),
		Source:  string(e.Source),
		Summary: e.Summary,
		Detail:  e.Detail,
	}

	// Merge context and cause into Context for transport.
	if len(e.Context) > 0 || e.Cause != nil {
		ctx := make(map[string]string, len(e.Context)+1)
		maps.Copy(ctx, e.Context)
		if e.Cause != nil {
			ctx["cause"] = e.Cause.Error()
		}
		dto.Context = ctx
	}
	return dto
}
