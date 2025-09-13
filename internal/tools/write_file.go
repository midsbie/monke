package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
)

var _ ToolProvider = (*WriteFileTool)(nil)

// WriteFileTool implements file writing
type WriteFileTool struct{ WS *workspace.Workspace }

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

func (t *WriteFileTool) Run(ctx context.Context, args *Args) *ToolResult {
	path, err := args.RequiredString("path")
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Note: content can be empty string, so we don't check for it
	content := args.String("content", "")
	createDirs := args.Bool("create_dirs", false)

	// Sanitize and resolve path within workspace
	if t.WS == nil {
		return &ToolResult{Error: fmt.Errorf("workspace not configured")}
	}
	absPath, err := t.WS.Sanitize(path)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("invalid path: %w", err),
		}
	}

	// Create parent directories if requested
	if createDirs {
		parentDir := filepath.Dir(absPath)
		if err := os.MkdirAll(parentDir, 0755); err != nil {
			return &ToolResult{
				Error: fmt.Errorf("failed to create parent directories: %w", err),
			}
		}
	}

	// Check if parent directory exists (if not creating dirs)
	if !createDirs {
		parentDir := filepath.Dir(absPath)
		if _, err := os.Stat(parentDir); os.IsNotExist(err) {
			return &ToolResult{
				Error: fmt.Errorf("parent directory does not exist: %s (use create_dirs=true to create)", parentDir),
			}
		}
	}

	// Check if target already exists and is a directory
	if info, err := os.Stat(absPath); err == nil && info.IsDir() {
		return &ToolResult{
			Error: fmt.Errorf("target path is a directory: %s", path),
		}
	}

	// Write the file
	if err := os.WriteFile(absPath, []byte(content), 0644); err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to write file: %w", err),
		}
	}

	// Prepare result message
	result := fmt.Sprintf("Successfully wrote %d bytes to %s", len(content), path)

	// Check if this was a new file creation
	if _, err := os.Stat(absPath); err == nil {
		if info, err := os.Stat(absPath); err == nil {
			if info.Size() == int64(len(content)) {
				// File was likely newly created or completely replaced
				result = fmt.Sprintf("Successfully created/wrote file %s (%d bytes)", path, len(content))
			}
		}
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}
