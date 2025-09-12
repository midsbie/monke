package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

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
	path := GetString(args, "path", "")
	if path == "" {
		return &ToolResult{
			Error: fmt.Errorf("path parameter is required"),
		}
	}

	// Extract optional parameters
	recursive := GetBool(args, "recursive", false)
	maxEntries := GetInt(args, "max_entries", 0)

	// Validate path exists and is a directory
	absPath, err := filepath.Abs(path)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("invalid path: %w", err),
		}
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("cannot access path: %w", err),
		}
	}

	if !info.IsDir() {
		return &ToolResult{
			Error: fmt.Errorf("path is not a directory: %s", path),
		}
	}

	// Build ls command
	args_ls := []string{"-la"}
	if recursive {
		args_ls = append(args_ls, "-R")
	}
	args_ls = append(args_ls, absPath)

	// Execute ls command
	cmd := exec.CommandContext(ctx, "ls", args_ls...)
	output, err := cmd.Output()
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to list directory: %w", err),
		}
	}

	result := string(output)

	// Apply max_entries limit if specified
	if maxEntries > 0 {
		lines := strings.Split(result, "\n")
		if len(lines) > maxEntries+10 { // +10 for headers and such
			lines = lines[:maxEntries+10]
			lines = append(lines, fmt.Sprintf("... (output truncated to %d entries)", maxEntries))
			result = strings.Join(lines, "\n")
		}
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}
