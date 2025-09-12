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
	code := GetString(args, "code", "")
	if code == "" {
		return &ToolResult{Error: fmt.Errorf("code parameter is required")}
	}

	// Check max characters limit
	maxChars := 8000
	if len(code) > maxChars {
		return &ToolResult{
			Error: fmt.Errorf("code snippet too long: %d characters (max: %d)", len(code), maxChars),
		}
	}

	language := GetString(args, "language", "")
	question := GetString(args, "question", "")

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

	// Provide basic structural analysis
	result.WriteString("Analysis:\n")
	
	lines := strings.Split(code, "\n")
	nonEmptyLines := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			nonEmptyLines++
		}
	}
	result.WriteString(fmt.Sprintf("- %d lines of code (%d non-empty)\n", len(lines), nonEmptyLines))

	// Language-specific analysis
	switch strings.ToLower(language) {
	case "go", "golang":
		if strings.Contains(code, "func ") {
			result.WriteString("- Contains function definitions\n")
		}
		if strings.Contains(code, "package ") {
			result.WriteString("- Includes package declaration\n")
		}
		if strings.Contains(code, "import ") {
			result.WriteString("- Has import statements\n")
		}
	case "javascript", "js", "typescript", "ts":
		if strings.Contains(code, "function ") || strings.Contains(code, "=>") {
			result.WriteString("- Contains function definitions\n")
		}
		if strings.Contains(code, "const ") || strings.Contains(code, "let ") || strings.Contains(code, "var ") {
			result.WriteString("- Declares variables\n")
		}
	case "python", "py":
		if strings.Contains(code, "def ") {
			result.WriteString("- Contains function definitions\n")
		}
		if strings.Contains(code, "class ") {
			result.WriteString("- Defines classes\n")
		}
		if strings.Contains(code, "import ") {
			result.WriteString("- Has import statements\n")
		}
	}

	// General patterns
	if strings.Contains(code, "//") || strings.Contains(code, "#") || strings.Contains(code, "/*") {
		result.WriteString("- Contains comments\n")
	}
	if strings.Contains(code, "TODO") || strings.Contains(code, "FIXME") {
		result.WriteString("- Has TODO/FIXME markers\n")
	}

	// Note about limitations
	result.WriteString("\nNote: This is a basic structural analysis. For detailed semantic explanations, consider reviewing the code manually or using specialized tools.\n")

	return &ToolResult{
		Content:       result.String(),
		IsTerminating: false,
	}
}
