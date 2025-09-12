package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*ReadFileTool)(nil)

// ReadFileTool implements file reading functionality
type ReadFileTool struct{}

// ToolInfo returns the schema information for the READ_FILE tool
func (t *ReadFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("READ_FILE", "Read a file; prefer byte ranges for large files.",
		map[string]*schema.ParameterInfo{
			"path":       str("Repo-relative path", true),
			"byte_start": integer("Start offset", false),
			"byte_end":   integer("End offset (exclusive)", false),
		},
		map[string]any{"idempotent": true, "readOnly": true, "max_bytes": 200000},
	)
}

// Run executes the file reading operation
func (t *ReadFileTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		return &ToolResult{
			Error: fmt.Errorf("path parameter must be a string"),
		}
	}

	// Extract optional byte range parameters
	var byteStart, byteEnd *int
	if bs, exists := args["byte_start"]; exists {
		if bsf, ok := bs.(float64); ok {
			bsi := int(bsf)
			byteStart = &bsi
		}
	}
	if be, exists := args["byte_end"]; exists {
		if bef, ok := be.(float64); ok {
			bei := int(bef)
			byteEnd = &bei
		}
	}

	// TODO: Implement actual file reading logic
	// This would integrate with your existing file system operations
	result := fmt.Sprintf("File content from %s", path)
	if byteStart != nil || byteEnd != nil {
		result += fmt.Sprintf(" (range: %v-%v)", byteStart, byteEnd)
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}
