package modelclient

import (
	"encoding/json"
	"sort"

	"github.com/cloudwego/eino/schema"
)

// DumpSchemaMessage returns a pretty JSON string containing the full contents of a
// *schema.Message. It avoids `omitempty` by copying into a local struct (so empty slices/maps and
// zero-values are shown), which is useful for debugging.
func DumpSchemaMessage(m *schema.Message) string {
	if m == nil {
		return "<nil *schema.Message>"
	}

	// Make Extra deterministic for tests/logs by sorting its keys (optional).
	// We'll rebuild a map in key order for stability of MarshalIndent output.
	var sortedExtra map[string]any
	if m.Extra != nil {
		keys := make([]string, 0, len(m.Extra))
		for k := range m.Extra {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		sortedExtra = make(map[string]any, len(m.Extra))
		for _, k := range keys {
			sortedExtra[k] = m.Extra[k]
		}
	}

	// Local mirror with no `omitempty` tags so everything appears in output.
	type dbg struct {
		Role             schema.RoleType          `json:"role"`
		Content          string                   `json:"content"`
		MultiContent     []schema.ChatMessagePart `json:"multi_content"`
		Name             string                   `json:"name"`
		ToolCalls        []schema.ToolCall        `json:"tool_calls"`
		ToolCallID       string                   `json:"tool_call_id"`
		ToolName         string                   `json:"tool_name"`
		ResponseMeta     *schema.ResponseMeta     `json:"response_meta"`
		ReasoningContent string                   `json:"reasoning_content"`
		Extra            map[string]any           `json:"extra"`
	}

	payload := dbg{
		Role:             m.Role,
		Content:          m.Content,
		MultiContent:     m.MultiContent,
		Name:             m.Name,
		ToolCalls:        m.ToolCalls,
		ToolCallID:       m.ToolCallID,
		ToolName:         m.ToolName,
		ResponseMeta:     m.ResponseMeta,
		ReasoningContent: m.ReasoningContent,
		Extra:            sortedExtra,
	}

	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		// Fall back to a minimal string if something goes wrong.
		return "DumpSchemaMessage: marshal error: " + err.Error()
	}
	return string(b)
}
