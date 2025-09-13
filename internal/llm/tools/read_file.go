package tools

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/cloudwego/eino/schema"
	utf8util "github.com/midsbie/monke/internal/ut8util"
	"github.com/midsbie/monke/internal/workspace"
)

var _ ToolProvider = (*ReadFileTool)(nil)

// TODO: make this configurable
const maxBytes = 32 * 1024 // 32KiB hard cap to prevent runaway responses

// ReadFileTool implements file reading functionality
type ReadFileTool struct{ WS *workspace.Workspace }

// ToolInfo returns the schema information for the READ_FILE tool
func (t *ReadFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("READ_FILE", "Read a file; optionally by line range for precise snippets.",
		map[string]*schema.ParameterInfo{
			"path":       str("Workspace-relative or absolute path within workspace", true),
			"start_line": integer("1-based start line (optional)", false),
			"end_line":   integer("inclusive end line (optional)", false),
		},
		map[string]any{
			"use_when":   []string{"need exact snippet of a known file"},
			"avoid_when": []string{"searching for where something is defined"},
		},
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

	// If line range provided, slice by lines; otherwise read capped whole-file
	startLine := args.Int("start_line", 0)
	endLine := args.Int("end_line", 0)
	if endLine > 0 {
		if startLine < 1 {
			return &ToolResult{Error: fmt.Errorf("start_line required when end_line is provided")}
		}
		if endLine < startLine {
			return &ToolResult{Error: fmt.Errorf("end_line must be >= start_line")}
		}
	} else if startLine > 0 {
		return &ToolResult{Error: fmt.Errorf("end_line required when start_line is provided")}
	} else if startLine < 0 || endLine < 0 {
		return &ToolResult{Error: fmt.Errorf("start_line and end_line must be >= 0")}
	}

	// TODO: use io.LimitedReader to read upto maxBytes + slack
	data, err := os.ReadFile(absPath)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to read file: %w", err),
		}
	}

	var transient []byte
	if startLine > 0 {
		lines := strings.Split(string(data), "\n")
		lo := max(startLine-1, 0)
		hi := min(endLine, len(lines))
		if lo >= len(lines) {
			return &ToolResult{Error: fmt.Errorf("start_line beyond EOF")}
		}

		seg := strings.Join(lines[lo:hi], "\n")
		transient = []byte(seg)
	} else {
		transient = []byte(data)
	}

	var content string
	if len(transient) > maxBytes {
		transient = transient[:maxBytes]
		transient = utf8util.TrimToValidUTF8(transient)
		content = fmt.Sprintf("\n\n[output truncated to %d bytes]", maxBytes)
	}

	content = string(transient) + content

	return &ToolResult{
		Content:       content,
		IsTerminating: false,
	}
}
