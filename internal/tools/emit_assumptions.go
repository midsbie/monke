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
	return makeToolInfo("EMIT_ASSUMPTIONS", "Surface inferred assumptions and associated risks explicitly.",
		map[string]*schema.ParameterInfo{
			"items": &schema.ParameterInfo{
				Type:     schema.Array,
				Required: true,
				ElemInfo: strArray("assumptions", true),
			},
		},
		map[string]any{
			"use_when":   []string{"facts are uncertain", "before planning or when confidence drops"},
			"avoid_when": []string{"have verified code evidence", "don't restate obvious truths"},
		},
	)
}

func (t *EmitAssumptionsTool) Run(ctx context.Context, args *Args) *ToolResult {
	items := args.ObjectSlice("items")
	if len(items) == 0 {
		return &ToolResult{Error: fmt.Errorf("items parameter is required")}
	}

	var result strings.Builder
	result.WriteString("Assumptions declared:\n")

	for i, item := range items {
		assumption := ""
		risk := ""
		if a, exists := item["assumption"]; exists {
			if aStr, ok := a.(string); ok {
				assumption = aStr
			}
		}
		if r, exists := item["risk"]; exists {
			if rStr, ok := r.(string); ok {
				risk = rStr
			}
		}

		result.WriteString(fmt.Sprintf("%d. Assumption: %s\n   Risk: %s\n", i+1, assumption, risk))
	}

	return &ToolResult{Content: result.String(), IsTerminating: false}
}
