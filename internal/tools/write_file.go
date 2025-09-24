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

type writeFileArgs struct {
	absPath string
	content string
}

func (t *WriteFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("WRITE_FILE", "Create or overwrite a single file (typically new files: tests, configs, scaffolds).",
		map[string]*schema.ParameterInfo{
			"path":    str("The path where the file should be written", true),
			"content": str("The content to write to the file", true),
		},
		map[string]any{
			"use_when":   []string{"adding net-new files or replacing simple generated artifacts"},
			"avoid_when": []string{"editing existing files with diffs (use APPLY_PATCH)"},
		},
	)
}

func (t *WriteFileTool) IsInternal() bool  { return false }
func (t *WriteFileTool) HumanName() string { return "Write file" }

func (t *WriteFileTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	path := escapePath(va.absPath)
	contentLen := len(va.content)

	return fmt.Sprintf("echo %q > %s  # %d bytes",
		truncateForPreview(va.content, 50), path, contentLen), nil
}

func (t *WriteFileTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Create parent directories by default
	parentDir := filepath.Dir(va.absPath)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to create parent directories: %w", err),
		}
	}

	// Check if target already exists and is a directory
	if info, err := os.Stat(va.absPath); err == nil && info.IsDir() {
		return &ToolResult{
			Error: fmt.Errorf("target path is a directory: %s", args.String("path", "")),
		}
	}

	// Write the file
	if err := os.WriteFile(va.absPath, []byte(va.content), 0644); err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to write file: %w", err),
		}
	}

	// Prepare result message
	path := args.String("path", "")
	result := fmt.Sprintf("Successfully wrote %d bytes to %s", len(va.content), path)

	// Check if this was a new file creation
	if _, err := os.Stat(va.absPath); err == nil {
		if info, err := os.Stat(va.absPath); err == nil {
			if info.Size() == int64(len(va.content)) {
				// File was likely newly created or completely replaced
				result = fmt.Sprintf("Successfully created/wrote file %s (%d bytes)", path, len(va.content))
			}
		}
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}

func (t *WriteFileTool) validateAndNormalizeArgs(args *Args) (*writeFileArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	path, err := args.RequiredString("path")
	if err != nil {
		return nil, err
	}

	// Note: content can be empty string, so we don't check for it
	content := args.String("content", "")

	// Check content size limit
	if len(content) > maxWriteSize {
		return nil, fmt.Errorf("content too large: %d bytes (max: %d)", len(content), maxWriteSize)
	}

	// Sanitize and resolve path within workspace
	absPath, err := t.WS.Sanitize(path)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	return &writeFileArgs{
		absPath: absPath,
		content: content,
	}, nil
}
