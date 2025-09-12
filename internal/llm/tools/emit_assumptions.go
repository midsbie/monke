package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*EmitAssumptionsTool)(nil)

// EmitAssumptionsTool implements assumption tracking
type EmitAssumptionsTool struct{}

func (t *EmitAssumptionsTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("EMIT_ASSUMPTIONS", "Declare assumptions and risks.",
		map[string]*schema.ParameterInfo{
			"items": &schema.ParameterInfo{
				Type: schema.Array, Required: true,
				ElemInfo: obj("Assumption item", true, map[string]*schema.ParameterInfo{
					"assumption": str("Assumption text", true),
					"risk":       str("Risk if false", true),
				}),
			},
		},
		map[string]any{"auditable": true},
	)
}

func (t *EmitAssumptionsTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	itemsRaw, ok := args["items"]
	if !ok {
		return &ToolResult{Error: fmt.Errorf("items parameter is required")}
	}

	var result strings.Builder
	result.WriteString("Assumptions declared:\n")

	if itemsSlice, ok := itemsRaw.([]any); ok {
		for i, item := range itemsSlice {
			if itemMap, ok := item.(map[string]any); ok {
				assumption := ""
				risk := ""
				if a, exists := itemMap["assumption"]; exists {
					if aStr, ok := a.(string); ok {
						assumption = aStr
					}
				}
				if r, exists := itemMap["risk"]; exists {
					if rStr, ok := r.(string); ok {
						risk = rStr
					}
				}

				result.WriteString(fmt.Sprintf("%d. Assumption: %s\n   Risk: %s\n", i+1, assumption, risk))
			}
		}
	}

	return &ToolResult{Content: result.String(), IsTerminating: false}
}
