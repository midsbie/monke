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

type emitAssumptionsArgs struct {
	assumptions []string
}

func (t *EmitAssumptionsTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("EMIT_ASSUMPTIONS", "Surface inferred assumptions and associated risks explicitly.",
		map[string]*schema.ParameterInfo{
			"assumptions": {
				Type:     schema.Array,
				Required: true,
				ElemInfo: &schema.ParameterInfo{Type: schema.String},
			},
		},
		map[string]any{
			"use_when":   []string{"facts are uncertain", "before planning or when confidence drops"},
			"avoid_when": []string{"have verified code evidence", "don't restate obvious truths"},
		},
	)
}

func (t *EmitAssumptionsTool) IsInternal() bool  { return true }
func (t *EmitAssumptionsTool) HumanName() string { return "Emit assumptions" }

func (t *EmitAssumptionsTool) Preview(ctx context.Context, args *Args) (string, error) {
	return "", nil
}

func (t *EmitAssumptionsTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}
	var result strings.Builder
	result.WriteString("Assumptions declared:\n")
	for i, a := range va.assumptions {
		result.WriteString(fmt.Sprintf("%d. %s\n", i+1, a))
	}

	return &ToolResult{Content: result.String()}
}

func (t *EmitAssumptionsTool) validateAndNormalizeArgs(args *Args) (*emitAssumptionsArgs, error) {
	list := args.StringSlice("assumptions", []string{})
	if len(list) == 0 {
		return nil, fmt.Errorf("assumptions parameter is required")
	}
	return &emitAssumptionsArgs{assumptions: list}, nil
}
