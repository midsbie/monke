package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*ExplainCodeTool)(nil)

// ExplainCodeTool implements code explanation functionality
type ExplainCodeTool struct{}

func (t *ExplainCodeTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("EXPLAIN_CODE", "Request explanation from user about a code snippet.",
		map[string]*schema.ParameterInfo{
			"language": str("Language hint", false),
			"code":     str("Snippet to explain", true),
			"question": str("Specific question", false),
		},
		map[string]any{"yieldsToUser": true},
	)
}

func (t *ExplainCodeTool) Run(ctx context.Context, args *Args) *ToolResult {
	code, err := args.RequiredString("code")
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Check max characters limit
	maxChars := 8000
	if len(code) > maxChars {
		return &ToolResult{
			Error: fmt.Errorf("code snippet too long: %d characters (max: %d)", len(code), maxChars),
		}
	}

	language := args.String("language", "")
	question := args.String("question", "")

	// Build explanation
	var result strings.Builder

	if question != "" {
		result.WriteString(fmt.Sprintf("Code explanation - %s:\n\n", question))
	} else {
		if language != "" {
			result.WriteString(fmt.Sprintf("Code explanation for %s:\n\n", language))
		} else {
			result.WriteString("Code explanation:\n\n")
		}
	}

	result.WriteString("```")
	if language != "" {
		result.WriteString(language)
	}
	result.WriteString(fmt.Sprintf("\n%s\n```\n\n", code))

	return &ToolResult{
		Content:       result.String(),
		IsTerminating: true,
	}
}
