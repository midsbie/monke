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
			"summary": str("What changed / why it works", true),
		},
		map[string]any{},
	)
}

// Run executes the done signaling operation
func (t *SignalDoneTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	summary, ok := args["summary"].(string)
	if !ok {
		return &ToolResult{
			Error: fmt.Errorf("summary parameter must be a string"),
		}
	}

	result := fmt.Sprintf("Task completed: %s", summary)

	return &ToolResult{
		Content:       result,
		IsTerminating: true, // This tool terminates reasoning
	}
}
