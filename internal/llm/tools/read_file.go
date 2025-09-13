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
// Parameters match_line, context_before and context_after align with mechanics of grep-like tools.
func (t *ReadFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("READ_FILE", "Read a file; ideally by line range for precise snippets.",
		map[string]*schema.ParameterInfo{
			"path":           str("Workspace-relative or absolute path within workspace", true),
			"match_line":     integer("1-based line number of interest (e.g. from GREP_REPO)", false),
			"context_before": integer("Number of lines to include before match_line", false),
			"context_after":  integer("Number of lines to include after match_line", false),
		},
		map[string]any{
			"use_when":   []string{"need exact snippet of a known file"},
			"avoid_when": []string{"searching for where something is defined"},
			"hint":       []string{"use the GREP_REPO tool to identify files of interest and line ranges"},
		},
	)
}

// Run executes the file reading operation
// Supported parameters:
//   - path (required)
//   - match_line (optional, 1-based)
//   - context_before (optional, >=0; requires match_line)
//   - context_after  (optional, >=0; requires match_line)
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

	// Read file (NOTE: for large files, consider io.LimitedReader in future)
	data, err := os.ReadFile(absPath)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to read file: %w", err),
		}
	}

	matchLine := args.Int("match_line", 0)
	ctxBefore := args.Int("context_before", 0)
	ctxAfter := args.Int("context_after", 0)

	// Validation
	if matchLine < 0 {
		return &ToolResult{Error: fmt.Errorf("match_line must be >= 0 (1-based; 0 to disable)")}
	}
	if ctxBefore < 0 || ctxAfter < 0 {
		return &ToolResult{Error: fmt.Errorf("context_before and context_after must be >= 0")}
	}
	if matchLine == 0 && (args.Has("context_before") || args.Has("context_after")) {
		return &ToolResult{Error: fmt.Errorf("context_before/context_after require match_line")}
	}

	var transient []byte
	if matchLine > 0 {
		lines := strings.Split(string(data), "\n")
		if matchLine < 1 || matchLine > len(lines) {
			return &ToolResult{Error: fmt.Errorf("match_line beyond EOF")}
		}

		lo := max(matchLine-1-ctxBefore, 0)
		hi := min(matchLine-1+ctxAfter+1, len(lines))
		seg := strings.Join(lines[lo:hi], "\n")
		transient = []byte(seg)
	} else {
		transient = data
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
