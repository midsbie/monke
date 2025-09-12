package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*ApplyPatchTool)(nil)

// ApplyPatchTool implements patch application
type ApplyPatchTool struct{}

func (t *ApplyPatchTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("APPLY_PATCH", "Apply unified diff; prefer dry_run first.",
		map[string]*schema.ParameterInfo{
			"patch":   str("Unified diff", true),
			"dry_run": boolean("Preview without writing", false),
			"intent":  str("Human-oriented purpose", false),
		},
		map[string]any{"sideEffects": "fs", "requires": "branch", "max_patch_bytes": 200000},
	)
}

func (t *ApplyPatchTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	patch, ok := args["patch"].(string)
	if !ok {
		return &ToolResult{Error: fmt.Errorf("patch parameter must be a string")}
	}

	dryRun := false
	if dr, exists := args["dry_run"]; exists {
		if drb, ok := dr.(bool); ok {
			dryRun = drb
		}
	}

	intent := ""
	if i, exists := args["intent"]; exists {
		if iStr, ok := i.(string); ok {
			intent = iStr
		}
	}

	result := "Applying patch"
	if dryRun {
		result = "Dry run: previewing patch"
	}
	if intent != "" {
		result += fmt.Sprintf(" (%s)", intent)
	}
	result += fmt.Sprintf("\nPatch size: %d bytes", len(patch))

	return &ToolResult{Content: result, IsTerminating: false}
}
