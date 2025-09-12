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
	return makeToolInfo("SIGNAL_DONE", "Declare success and list artifacts.",
		map[string]*schema.ParameterInfo{
			"summary": str("Summary of steps taken and changes made", true),
		},
		map[string]any{},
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
