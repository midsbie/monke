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
	questionsRaw, ok := args["questions"]
	if !ok {
		return &ToolResult{
			Error: fmt.Errorf("questions parameter is required"),
		}
	}

	// Convert questions to string slice
	var questions []string
	if questionsSlice, ok := questionsRaw.([]any); ok {
		for _, q := range questionsSlice {
			if qStr, ok := q.(string); ok {
				questions = append(questions, qStr)
			}
		}
	} else {
		return &ToolResult{
			Error: fmt.Errorf("questions parameter must be an array of strings"),
		}
	}

	if len(questions) == 0 {
		return &ToolResult{
			Error: fmt.Errorf("at least one question is required"),
		}
	}

	// Build the result content
	var result strings.Builder
	result.WriteString("User input requested:\n")

	for i, question := range questions {
		result.WriteString(fmt.Sprintf("%d. %s\n", i+1, question))
	}

	// Add rationale if provided
	if why, exists := args["why"]; exists {
		if whyStr, ok := why.(string); ok && whyStr != "" {
			result.WriteString(fmt.Sprintf("\nRationale: %s", whyStr))
		}
	}

	return &ToolResult{
		Content:       result.String(),
		IsTerminating: true, // User input requests terminate reasoning
	}
}
