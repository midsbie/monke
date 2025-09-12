package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*ListDirTool)(nil)

// ListDirTool implements directory listing functionality
type ListDirTool struct{}

// ToolInfo returns the schema information for the LIST_DIR tool
func (t *ListDirTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("LIST_DIR", "List entries in a directory.",
		map[string]*schema.ParameterInfo{
			"path":        str("Repo-relative path", true),
			"recursive":   boolean("Recurse into subdirs", false),
			"max_entries": integer("Limit results", false),
		},
		map[string]any{"idempotent": true, "readOnly": true},
	)
}

// Run executes the directory listing operation
func (t *ListDirTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		return &ToolResult{
			Error: fmt.Errorf("path parameter must be a string"),
		}
	}

	// Extract optional parameters
	recursive := false
	if r, exists := args["recursive"]; exists {
		if rb, ok := r.(bool); ok {
			recursive = rb
		}
	}

	maxEntries := 0
	if me, exists := args["max_entries"]; exists {
		if mef, ok := me.(float64); ok {
			maxEntries = int(mef)
		}
	}

	// TODO: Implement actual directory listing logic
	// This would integrate with your existing file system operations
	result := fmt.Sprintf("Directory listing for %s (recursive: %t, max: %d)",
		path, recursive, maxEntries)

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}
