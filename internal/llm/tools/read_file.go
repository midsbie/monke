package tools

import (
	"context"
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
)

var _ ToolProvider = (*ReadFileTool)(nil)

const maxBytes = 200000 // Limit from ToolInfo extra

// ReadFileTool implements file reading functionality
type ReadFileTool struct{ WS *workspace.Workspace }

// ToolInfo returns the schema information for the READ_FILE tool
func (t *ReadFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("READ_FILE", "Read a file; prefer byte ranges for large files.",
		map[string]*schema.ParameterInfo{
			"path": str("Workspace-relative or absolute path within workspace", true),
		},
		map[string]any{"idempotent": true, "readOnly": true, "max_bytes": 200000},
	)
}

// Run executes the file reading operation
func (t *ReadFileTool) Run(ctx context.Context, args *Args) *ToolResult {
	path, err := args.RequiredString("path")
	if err != nil {
		return &ToolResult{Error: err}
	}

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

	// Check if file exists and is readable
	info, err := os.Stat(absPath)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("cannot access file: %w", err),
		}
	}

	if info.IsDir() {
		return &ToolResult{
			Error: fmt.Errorf("path is a directory, not a file: %s", path),
		}
	}

	// Read file content
	var data []byte

	// Read entire file (up to max)
	data, err = os.ReadFile(absPath)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to read file: %w", err),
		}
	}

	if len(data) > maxBytes {
		data = data[:maxBytes]
	}

	// Check if content is valid UTF-8 text
	content := string(data)
	if !utf8.Valid(data) {
		return &ToolResult{
			Content:       fmt.Sprintf("File %s contains binary data (showing first %d bytes as hex):\n%x", path, len(data), data),
			IsTerminating: false,
		}
	}

	if len(data) == maxBytes && int64(len(data)) < info.Size() {
		content += fmt.Sprintf("\n\n[File truncated at %d bytes; original size: %d bytes]", maxBytes, info.Size())
	}

	return &ToolResult{
		Content:       content,
		IsTerminating: false,
	}
}
