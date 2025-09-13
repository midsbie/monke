package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*SignalDoneTool)(nil)

// SignalDoneTool implements reasoning termination functionality
type SignalDoneTool struct{}

// ToolInfo returns the schema information for the SIGNAL_DONE tool
func (t *SignalDoneTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("SIGNAL_DONE", "Declare completion and summarize what was produced/changed.",
		map[string]*schema.ParameterInfo{
			"summary": str("Summary of what was accomplished and any artifacts created", true),
		},
		map[string]any{
			"use_when":   []string{"work for the current request is complete and audited"},
			"avoid_when": []string{"outstanding steps/tests remain", "prefer EMIT_TODO_LIST if follow-ups exist"},
		},
	)
}

// Run executes the done signaling operation
func (t *SignalDoneTool) Run(ctx context.Context, args *Args) *ToolResult {
	summary, err := args.RequiredString("summary")
	if err != nil {
		return &ToolResult{Error: err}
	}

	result := fmt.Sprintf("Task completed: %s", summary)

	return &ToolResult{
		Content:       result,
		IsTerminating: true, // This tool terminates reasoning
	}
}
