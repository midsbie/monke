package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*FindFilesTool)(nil)

// FindFilesTool implements file searching functionality
type FindFilesTool struct{}

// ToolInfo returns the schema information for the FIND_FILES tool
func (t *FindFilesTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("FIND_FILES", "Find files by glob/regex/type.",
		map[string]*schema.ParameterInfo{
			"root":        str("Search root", true),
			"name_glob":   str("Glob like **/*.go", false),
			"path_regex":  str("Path regex", false),
			"type":        str("file|dir|symlink", false),
			"max_results": integer("Limit", false),
		},
		map[string]any{"idempotent": true, "readOnly": true},
	)
}

// Run executes the file finding operation
func (t *FindFilesTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	root, ok := args["root"].(string)
	if !ok {
		return &ToolResult{
			Error: fmt.Errorf("root parameter must be a string"),
		}
	}

	// Extract optional parameters
	nameGlob := ""
	if ng, exists := args["name_glob"]; exists {
		if ngStr, ok := ng.(string); ok {
			nameGlob = ngStr
		}
	}

	pathRegex := ""
	if pr, exists := args["path_regex"]; exists {
		if prStr, ok := pr.(string); ok {
			pathRegex = prStr
		}
	}

	fileType := ""
	if ft, exists := args["type"]; exists {
		if ftStr, ok := ft.(string); ok {
			fileType = ftStr
		}
	}

	maxResults := 0
	if mr, exists := args["max_results"]; exists {
		if mrf, ok := mr.(float64); ok {
			maxResults = int(mrf)
		}
	}

	// TODO: Implement actual file finding logic
	result := fmt.Sprintf("Finding files in %s", root)
	if nameGlob != "" {
		result += fmt.Sprintf(" with glob: %s", nameGlob)
	}
	if pathRegex != "" {
		result += fmt.Sprintf(" matching regex: %s", pathRegex)
	}
	if fileType != "" {
		result += fmt.Sprintf(" of type: %s", fileType)
	}
	if maxResults > 0 {
		result += fmt.Sprintf(" (limit: %d)", maxResults)
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}
