package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*ExplainCodeTool)(nil)

// ExplainCodeTool implements code explanation functionality
type ExplainCodeTool struct{}

func (t *ExplainCodeTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("EXPLAIN_CODE", "Explain a small code snippet or answer a focused question.",
		map[string]*schema.ParameterInfo{
			"language": str("Language hint", false),
			"code":     str("Snippet to explain", true),
			"question": str("Specific question", false),
		},
		map[string]any{"idempotent": true, "readOnly": true, "max_chars": 8000},
	)
}

func (t *ExplainCodeTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	code, ok := args["code"].(string)
	if !ok {
		return &ToolResult{Error: fmt.Errorf("code parameter must be a string")}
	}

	language := ""
	if l, exists := args["language"]; exists {
		if lStr, ok := l.(string); ok {
			language = lStr
		}
	}

	question := ""
	if q, exists := args["question"]; exists {
		if qStr, ok := q.(string); ok {
			question = qStr
		}
	}

	result := fmt.Sprintf("Code explanation for %s code snippet", language)
	if question != "" {
		result += fmt.Sprintf(" (question: %s)", question)
	}
	result += fmt.Sprintf("\nCode:\n%s", code)

	return &ToolResult{Content: result, IsTerminating: false}
}
