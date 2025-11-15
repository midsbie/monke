package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/martinohmann/go-difflib/difflib"
	"github.com/midsbie/monke/internal/workspace"
)

var _ Provider = (*EditFileTool)(nil)

// EditFileTool performs safe literal edits on existing files.
// It rejects attempts to edit files that do not exist.
type EditFileTool struct {
	WS       *workspace.Workspace
	toolInfo *schema.ToolInfo
}

type editArgs struct {
	path      workspace.Path
	oldString string
	newString string
}

// NewEditFileTool creates a new EditFileTool with cached schema
func NewEditFileTool(ws *workspace.Workspace) *EditFileTool {
	return &EditFileTool{
		WS: ws,
		toolInfo: makeToolInfo(
			"EDIT_FILE",
			`
Edit a file by applying an exact literal replacement.

Behavior:
- Exactly one occurrence of 'old_string' in the target file is replaced with 'new_string'.
- Fails if file does not exist.
- Fails if 'old_string' is empty or not found.

Use When:
- The file exists.

Avoid When:
- Creating new files.`,
			map[string]*schema.ParameterInfo{
				"path":       str("Workspace-relative path to the file to modify", true),
				"old_string": str("MUST be the exact literal text to replace, including all whitespace, indentation, newlines, and surrounding code", true),
				"new_string": str("Exact literal replacement text", true),
			},
			nil,
		),
	}
}

func (t *EditFileTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *EditFileTool) Name() string               { return t.toolInfo.Name }
func (t *EditFileTool) HumanName() string          { return "Edit file" }
func (t *EditFileTool) IsInternal() bool           { return false }
func (t *EditFileTool) IsSafe() bool               { return false }

// PermissionText computes and returns the diff that would result from running the tool.
func (t *EditFileTool) PermissionText(args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	current, exists, err := readFileText(va.path)
	if err != nil {
		return "", err
	}

	rel := va.path.Rel()
	if !exists {
		return "", fmt.Errorf("file not found for edit: %s", rel)
	}

	occ := strings.Count(current, va.oldString)
	if occ == 0 {
		return "", fmt.Errorf("old_string not found in %s", rel)
	} else if occ > 1 {
		return "", fmt.Errorf(
			"old_string matches %d occurrences in %s; edit requires a unique match", occ, rel)
	}

	proposed := strings.Replace(current, va.oldString, va.newString, 1)
	if proposed == current {
		return "", fmt.Errorf("no changes to apply for %s", rel)
	}

	return computeDiff(va.path, current, proposed)
}

func (t *EditFileTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	current, exists, err := readFileText(va.path)
	if err != nil {
		return ToolFailure{Err: err}
	}

	rel := va.path.Rel()
	if !exists {
		return ToolFailure{Err: fmt.Errorf("file not found for edit: %s", rel)}
	}

	occ := strings.Count(current, va.oldString)
	if occ == 0 {
		return ToolFailure{Err: fmt.Errorf("old_string not found in %s", rel)}
	} else if occ > 1 {
		return ToolFailure{Err: fmt.Errorf(
			"old_string matches %d occurrences in %s; edit requires a unique match", occ, rel)}
	}

	proposed := strings.Replace(current, va.oldString, va.newString, 1)
	if proposed == current {
		return ToolFailure{Err: fmt.Errorf("no changes to apply for %s", rel)}
	} else if len(proposed) > maxWriteSize {
		return ToolFailure{Err: fmt.Errorf(
			"resulting file too large: %d bytes (max: %d)", len(proposed), maxWriteSize)}
	} else if err := t.WS.MkdirParents(va.path); err != nil {
		return ToolFailure{Err: err}
	} else if err := os.WriteFile(va.path.Abs(), []byte(proposed), 0o644); err != nil {
		return ToolFailure{Err: fmt.Errorf("failed to write updated file: %w", err)}
	}

	diff, err := computeDiff(va.path, current, proposed)
	if err != nil {
		return ToolFailure{Err: err}
	}

	oldLines := len(strings.Split(current, "\n"))
	newLines := len(strings.Split(proposed, "\n"))
	delta := newLines - oldLines
	summary := fmt.Sprintf("Modified %s (%d lines, %+d)", rel, newLines, delta)

	return ToolSuccess{
		Content:       fmt.Sprintf("Modified file: %s (1 replacement)\n\n%s", rel, diff),
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"lines": newLines, "delta": delta},
	}
}

func (t *EditFileTool) validateAndNormalizeArgs(args *Args) (*editArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	filePath, err := args.RequiredString("path")
	if err != nil {
		return nil, err
	} else if strings.TrimSpace(filePath) == "" {
		return nil, fmt.Errorf("path cannot be empty")
	} else if filepath.IsAbs(filePath) {
		return nil, fmt.Errorf("path must be workspace-relative, not absolute")
	}

	// must be an existing file
	path, err := resolveFile(t.WS, filePath)
	if err != nil {
		return nil, err
	}

	oldString, err := args.RequiredString("old_string")
	if err != nil {
		return nil, err
	} else if strings.TrimSpace(oldString) == "" {
		return nil, fmt.Errorf("old_string cannot be empty")
	}

	newString, err := args.RequiredString("new_string")
	if err != nil {
		return nil, err
	} else if strings.TrimSpace(newString) == "" {
		return nil, fmt.Errorf("new_string cannot be empty")
	}

	return &editArgs{
		path:      path,
		oldString: normalizeLF(oldString),
		newString: normalizeLF(newString),
	}, nil
}

func computeDiff(p workspace.Path, a, b string) (string, error) {
	r := p.Rel()
	diff := difflib.UnifiedDiff{
		A:        difflib.SplitLines(a),
		B:        difflib.SplitLines(b),
		FromFile: r,
		ToFile:   r,
		Context:  3,
	}
	text, err := difflib.GetUnifiedDiffString(diff)
	if err != nil {
		return "", fmt.Errorf("failed to compute diff: %w", err)
	}

	return text, nil
}

func readFileText(p workspace.Path) (string, bool, error) {
	data, err := os.ReadFile(p.Abs())
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}

	return normalizeLF(string(data)), true, nil
}

func normalizeLF(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}
