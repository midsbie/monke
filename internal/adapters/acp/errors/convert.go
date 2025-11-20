package acperrors

import (
	"errors"
	"maps"
)

// ErrorDTOConverter defines the interface for errors that can be converted to ErrorDTO.
// This avoids direct dependency on the internal/agent package.
type ErrorDTOConverter interface {
	ToDTO() *ErrorDTO
}

// ErrorToMeta converts a Go error to ACP metadata.
// If the error implements ErrorDTOConverter, it uses ToDTO for structured conversion.
// Otherwise, it creates a generic error representation.
// Returns the updated metadata map.
func ErrorToMeta(meta map[string]any, err error) map[string]any {
	if err == nil {
		return meta
	}

	if meta == nil {
		meta = make(map[string]any)
	}

	// Try to convert to ErrorDTO first
	var converter ErrorDTOConverter
	if errors.As(err, &converter) {
		dto := converter.ToDTO()
		maps.Copy(meta, dto.ToMeta())
		return meta
	}

	// Fallback: generic error representation aligned with ErrorDTO fields.
	meta["code"] = "unknown"
	meta["summary"] = err.Error()
	return meta
}
