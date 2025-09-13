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
	return makeToolInfo("REQUEST_USER_INPUT", "Ask the smallest set of targeted questions to unblock progress.",
		map[string]*schema.ParameterInfo{
			"questions": strArray("Array of specific questions to ask the user", true),
			"why":       str("Brief explanation of why these questions are needed", false),
		},
		map[string]any{
			"use_when":   []string{"a decision is product-facing or exploration cannot proceed safely"},
			"avoid_when": []string{"can proceed by inspecting the codebase/tools without user input"},
		},
	)
}

// Run executes the user input request operation
func (t *RequestUserInputTool) Run(ctx context.Context, args *Args) *ToolResult {
	questions := args.StringSlice("questions", nil)
	if len(questions) == 0 {
		return &ToolResult{
			Error: fmt.Errorf("questions parameter is required and must contain at least one question"),
		}
	}

	why := args.String("why", "")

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
