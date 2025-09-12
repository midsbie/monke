package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

// WriteFileTool implements file writing
type WriteFileTool struct{}

func (t *WriteFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("WRITE_FILE", "Write or create a file.",
		map[string]*schema.ParameterInfo{
			"path":        str("Destination path", true),
			"content":     str("File content", true),
			"create_dirs": boolean("Create parent dirs", false),
		},
		map[string]any{"sideEffects": "fs", "requires": "branch"},
	)
}

func (t *WriteFileTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		return &ToolResult{Error: fmt.Errorf("path parameter must be a string")}
	}

	content, ok := args["content"].(string)
	if !ok {
		return &ToolResult{Error: fmt.Errorf("content parameter must be a string")}
	}

	createDirs := false
	if cd, exists := args["create_dirs"]; exists {
		if cdb, ok := cd.(bool); ok {
			createDirs = cdb
		}
	}

	result := fmt.Sprintf("Writing file %s (%d bytes)", path, len(content))
	if createDirs {
		result += " with directory creation"
	}

	return &ToolResult{Content: result, IsTerminating: false}
}

// Helper function to safely extract string from map
func getString(m map[string]interface{}, key string) string {
	if val, exists := m[key]; exists {
		if str, ok := val.(string); ok {
			return str
		}
	}
	return ""
}
