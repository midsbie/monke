package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
)

var _ ToolProvider = (*ListDirTool)(nil)

// ListDirTool implements directory listing functionality
type ListDirTool struct{ WS *workspace.Workspace }

// ToolInfo returns the schema information for the LIST_DIR tool
func (t *ListDirTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("LIST_DIR", "Enumerate directory contents (optionally recursive) inside workspace.",
		map[string]*schema.ParameterInfo{
			"path":        str("The directory to search in", true),
			"recursive":   boolean("Recurse into subdirectories", false),
			"max_entries": integer("Limit output to first N entries", false),
		},
		map[string]any{
			"use_when":   []string{"need a quick map of files/dirs before searching or reading"},
			"avoid_when": []string{"already know exact paths", "need content or text search"},
		},
	)
}

// Run executes the directory listing operation
func (t *ListDirTool) Run(ctx context.Context, args *Args) *ToolResult {
	path, err := args.RequiredString("path")
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Extract optional parameters
	recursive := args.Bool("recursive", false)
	maxEntries := args.Int("max_entries", 0)

	// Sanitize path within workspace
	if t.WS == nil {
		return &ToolResult{Error: fmt.Errorf("workspace not configured")}
	}
	absPath, err := t.WS.Sanitize(path)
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
