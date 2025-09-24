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

// TODO: make configurable
const maxEntries = 1000

var _ ToolProvider = (*ListDirTool)(nil)

// ListDirTool implements directory listing functionality
type ListDirTool struct{ WS *workspace.Workspace }

type listDirArgs struct {
	absPath   string
	recursive bool
}

// ToolInfo returns the schema information for the LIST_DIR tool
func (t *ListDirTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("LIST_DIR", "Enumerate directory contents (optionally recursive) inside workspace.",
		map[string]*schema.ParameterInfo{
			"path":      str("The directory to search in", true),
			"recursive": boolean("Recurse into subdirectories", false),
		},
		map[string]any{
			"use_when":   []string{"need a quick map of files/dirs before searching or reading"},
			"avoid_when": []string{"already know exact paths", "need content or text search"},
		},
	)
}

func (t *ListDirTool) IsInternal() bool  { return false }
func (t *ListDirTool) HumanName() string { return "List directory" }

func (t *ListDirTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	_, shell, err := t.buildCmd(ctx, va)
	if err != nil {
		return "", err
	}

	return shell, nil
}

func (t *ListDirTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	cmd, _, err := t.buildCmd(ctx, va)
	if err != nil {
		return &ToolResult{Error: err}
	}

	output, err := cmd.Output()
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to list directory: %w", err),
		}
	}

	result := string(output)

	// Apply max_entries limit if specified
	lines := strings.Split(result, "\n")
	if len(lines) > maxEntries+10 { // +10 for headers and such
		lines = lines[:maxEntries+10]
		lines = append(lines, fmt.Sprintf("... (output truncated to %d entries)", maxEntries))
		result = strings.Join(lines, "\n")
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}

func (t *ListDirTool) validateAndNormalizeArgs(args *Args) (*listDirArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	path, err := args.RequiredString("path")
	if err != nil {
		return nil, err
	}

	recursive := args.Bool("recursive", false)

	absPath, err := t.WS.Sanitize(path)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("cannot access path: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("path is not a directory: %s", path)
	}

	return &listDirArgs{
		absPath:   absPath,
		recursive: recursive,
	}, nil
}

// buildCmd centralizes validation, workspace sanitization, and shell composition.
// Returns the *exec.Cmd to run and the exact shell string for Preview/UI.
func (t *ListDirTool) buildCmd(ctx context.Context, va *listDirArgs) (*exec.Cmd, string, error) {
	lsArgs := []string{"-la"}
	if va.recursive {
		lsArgs = append(lsArgs, "-R")
	}
	lsArgs = append(lsArgs, va.absPath)

	shell := "ls " + strings.Join(lsArgs, " ")
	cmd := exec.CommandContext(ctx, "ls", lsArgs...)
	return cmd, shell, nil
}
