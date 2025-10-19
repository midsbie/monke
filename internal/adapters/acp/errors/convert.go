package acperrors

import (
	"errors"
)

// AgentErrorConverter defines the interface for errors that can be converted to ErrorDTO.
// This avoids direct dependency on the internal/agent package.
type AgentErrorConverter interface {
	ToDTO() *ErrorDTO
}

// ErrorToMeta converts a Go error to ACP metadata.
// If the error implements AgentErrorConverter, it uses ToDTO for structured conversion.
// Otherwise, it creates a simple error message in the metadata.
// Returns nil if err is nil.
func ErrorToMeta(err error) map[string]any {
	if err == nil {
		return nil
	}

	meta := make(map[string]any)

	// Try to convert to AgentError first
	var converter AgentErrorConverter
	if errors.As(err, &converter) {
		dto := converter.ToDTO()
		for k, v := range dto.ToMeta() {
			meta[k] = v
		}
		return meta
	}

	// Fallback: generic error message
	meta["code"] = "unknown"
	meta["message"] = err.Error()
	return meta
}
