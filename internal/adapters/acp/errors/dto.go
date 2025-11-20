package acperrors

import (
	"encoding/json"
	"fmt"
	"maps"
)

// ErrorDTO represents structured error information serialized across ACP transport.
// It is intentionally transport-agnostic and mirrors the shape of the internal
// error model (code, source, summary, detail, context).
type ErrorDTO struct {
	Code    string            `json:"code"`
	Source  string            `json:"source,omitempty"`
	Summary string            `json:"summary"`
	Detail  string            `json:"detail,omitempty"`
	Context map[string]string `json:"context,omitempty"`
}

// Error implements the error interface for ErrorDTO.
func (e *ErrorDTO) Error() string {
	if e.Code != "" && e.Summary != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Summary)
	}
	if e.Summary != "" {
		return e.Summary
	}
	return e.Code
}

// ToMeta converts ErrorDTO to ACP metadata format.
// Returns a map suitable for embedding in acp.PromptResponse.Meta (which is of type any).
func (e *ErrorDTO) ToMeta() map[string]any {
	meta := make(map[string]any)
	if b, err := json.Marshal(e); err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			maps.Copy(meta, m)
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

	if src, ok := m["source"].(string); ok {
		dto.Source = src
		hasError = true
	}

	if summary, ok := m["summary"].(string); ok {
		dto.Summary = summary
		hasError = true
	}

	if detail, ok := m["detail"].(string); ok {
		dto.Detail = detail
		hasError = true
	}

	if ctx, ok := m["context"].(map[string]any); ok && ctx != nil {
		dto.Context = make(map[string]string)
		for k, v := range ctx {
			if str, ok := v.(string); ok {
				dto.Context[k] = str
			}
		}
	}

	if !hasError {
		return nil
	}

	return dto
}
