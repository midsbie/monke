package agent

import (
	"fmt"

	acperrors "github.com/midsbie/monke/internal/adapters/acp/errors"
)

// AgentError is a structured error type for agent-related failures.
// It supports serialization to ErrorDTO for transport across protocol boundaries.
type AgentError struct {
	Code    string `json:"code"`    // A machine-readable code like "model_generation_failed"
	Message string `json:"message"` // A human-friendly message for the TUI
	Cause   error  `json:"-"`       // The original underlying error for logging (not serialized)
}

func (e *AgentError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *AgentError) Unwrap() error {
	return e.Cause
}

// ToDTO converts AgentError to a wire-safe ErrorDTO for ACP transport.
func (e *AgentError) ToDTO() *acperrors.ErrorDTO {
	return &acperrors.ErrorDTO{
		Code:    e.Code,
		Message: e.Message,
	}
}
