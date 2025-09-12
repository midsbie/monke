package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*RequestUserInputTool)(nil)

// RequestUserInputTool implements user interaction functionality
type RequestUserInputTool struct{}

// ToolInfo returns the schema information for the REQUEST_USER_INPUT tool
func (t *RequestUserInputTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("REQUEST_USER_INPUT", "Ask targeted questions to unblock progress.",
		map[string]*schema.ParameterInfo{
			"questions": strArray("Questions to user", true),
			"why":       str("Brief rationale", false),
		},
		map[string]any{"yieldsToUser": true},
	)
}

// Run executes the user input request operation
func (t *RequestUserInputTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	questions := GetStringSlice(args, "questions", nil)
	if len(questions) == 0 {
		return &ToolResult{
			Error: fmt.Errorf("questions parameter is required and must contain at least one question"),
		}
	}

	why := GetString(args, "why", "")

	// Build the result content
	var result strings.Builder
	result.WriteString("User input requested:\n")

	for i, question := range questions {
		result.WriteString(fmt.Sprintf("%d. %s\n", i+1, question))
	}

	// Add rationale if provided
	if why != "" {
		result.WriteString(fmt.Sprintf("\nRationale: %s", why))
	}

	return &ToolResult{
		Content:       result.String(),
		IsTerminating: true, // User input requests terminate reasoning
	}
}
