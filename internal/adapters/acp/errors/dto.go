package acperrors

import (
	"encoding/json"
	"fmt"
)

// ErrorDTO represents error information that can be serialized across ACP transport.
// This is the wire format for errors sent via ACP metadata.
type ErrorDTO struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// Error implements the error interface for ErrorDTO
func (e *ErrorDTO) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return e.Message
}

// ToMeta converts ErrorDTO to ACP metadata format.
// Returns a map suitable for embedding in acp.PromptResponse.Meta (which is of type any).
func (e *ErrorDTO) ToMeta() map[string]any {
	meta := make(map[string]any)
	if b, err := json.Marshal(e); err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			for k, v := range m {
				meta[k] = v
			}
		}
	}
	return meta
}

// ExtractFromMeta attempts to extract an ErrorDTO from ACP metadata.
// Returns nil if no error information is found in the metadata.
func ExtractFromMeta(meta any) *ErrorDTO {
	if meta == nil {
		return nil
	}

	var m map[string]any
	switch v := meta.(type) {
	case map[string]any:
		m = v
	case json.RawMessage:
		if err := json.Unmarshal(v, &m); err != nil {
			return nil
		}
	case []byte:
		if err := json.Unmarshal(v, &m); err != nil {
			return nil
		}
	default:
		return nil
	}

	// Try to extract error fields
	dto := &ErrorDTO{}
	hasError := false

	if code, ok := m["code"].(string); ok {
		dto.Code = code
		hasError = true
	}

	if msg, ok := m["message"].(string); ok {
		dto.Message = msg
		hasError = true
	}

	if details, ok := m["details"].(map[string]any); ok && details != nil {
		dto.Details = make(map[string]string)
		for k, v := range details {
			if str, ok := v.(string); ok {
				dto.Details[k] = str
			}
		}
	}

	if !hasError {
		return nil
	}

	return dto
}
