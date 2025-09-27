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

var _ ToolProvider = (*EditFileTool)(nil)

// EditFileTool now performs safe literal edits instead of shelling out to `patch`.
type EditFileTool struct{ WS *workspace.Workspace }

type editArgs struct {
	path      workspace.Path
	oldString string
	newString string
}

func (t *EditFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo(
		"EDIT_FILE",
		`
Create or edit a file by applying an exact literal replacement.

Behavior:
- If old_string is omitted or empty, a new file is created with new_string; fails if file already
  exists.
- Otherwise, exactly one occurrence of old_string in the target file is replaced with new_string`,
		map[string]*schema.ParameterInfo{
			"path":       str("Workspace-relative path to the file to modify/create", true),
			"old_string": str("Exact literal text to replace. Empty ONLY when creating a new file.", false),
			"new_string": str("Exact literal replacement text or full file content when creating", true),
		},
		nil,
	)
}

func (t *EditFileTool) IsInternal() bool  { return false }
func (t *EditFileTool) HumanName() string { return "Edit file" }

// Preview computes and returns the diff that would result from running the tool.
func (t *EditFileTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	current, exists, err := readFileText(va.path)
	if err != nil {
		return "", err
	}

	rel := va.path.Rel()
	if va.oldString == "" {
		if exists {
			return "", fmt.Errorf("attempted to create file that already exists: %s", rel)
		}
	} else if !exists {
		return "", fmt.Errorf("file not found for edit: %s", rel)
	}

	var proposed string
	if !exists {
		proposed = va.newString
	} else {
		occ := strings.Count(current, va.oldString)
		if occ == 0 {
			return "", fmt.Errorf("old_string not found in %s", rel)
		} else if occ > 1 {
			return "", fmt.Errorf(
				"old_string matches %d occurrences in %s; edit requires a unique match", occ, rel)
		}

		proposed = strings.Replace(current, va.oldString, va.newString, 1)
		if proposed == current {
			return "", fmt.Errorf("no changes to apply for %s", rel)
		}
	}

	return computeDiff(rel, current, proposed), nil
}

func (t *EditFileTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	current, exists, err := readFileText(va.path)
	if err != nil {
		return &ToolResult{Error: err}
	}

	rel := va.path.Rel()
	if va.oldString == "" {
		if exists {
			return &ToolResult{Error: fmt.Errorf("attempted to create file that already exists: %s", rel)}
		} else if len(va.newString) > maxWriteSize {
			return &ToolResult{Error: fmt.Errorf(
				"new_string too large: %d bytes (max: %d)", len(va.newString), maxWriteSize)}
		} else if err := t.WS.MkdirParents(va.path); err != nil {
			return &ToolResult{Error: err}
		} else if err := os.WriteFile(va.path.Abs(), []byte(va.newString), 0o644); err != nil {
			return &ToolResult{Error: fmt.Errorf("failed to write new file: %w", err)}
		}

		diff := computeDiff(rel, "", va.newString)
		return &ToolResult{
			Content:       fmt.Sprintf("Created new file: %s\n\n%s", rel, diff),
			IsTerminating: false,
		}
	}

	if !exists {
		return &ToolResult{Error: fmt.Errorf("file not found for edit: %s", rel)}
	}

	occ := strings.Count(current, va.oldString)
	if occ == 0 {
		return &ToolResult{Error: fmt.Errorf("old_string not found in %s", rel)}
	} else if occ > 1 {
		return &ToolResult{Error: fmt.Errorf(
			"old_string matches %d occurrences in %s; edit requires a unique match", occ, rel)}
	}

	proposed := strings.Replace(current, va.oldString, va.newString, 1)
	if proposed == current {
		return &ToolResult{Error: fmt.Errorf("no changes to apply for %s", rel)}
	} else if len(proposed) > maxWriteSize {
		return &ToolResult{Error: fmt.Errorf(
			"resulting file too large: %d bytes (max: %d)", len(proposed), maxWriteSize)}
	} else if err := t.WS.MkdirParents(va.path); err != nil {
		return &ToolResult{Error: err}
	} else if err := os.WriteFile(va.path.Abs(), []byte(proposed), 0o644); err != nil {
		return &ToolResult{Error: fmt.Errorf("failed to write updated file: %w", err)}
	}

	diff := computeDiff(rel, current, proposed)
	return &ToolResult{
		Content:       fmt.Sprintf("Modified file: %s (1 replacement)\n\n%s", rel, diff),
		IsTerminating: false,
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

	oldString := args.String("old_string", "")
	var path workspace.Path
	if oldString == "" {
		// allow non-existent targets; only disallow existing dirs
		path, err = t.WS.Resolve(filePath)
		if err != nil {
			return nil, err
		}

		if ok, err := t.WS.IsDir(path); err == nil && ok {
			return nil, fmt.Errorf("path is a directory: %s", path.Rel())
		}
	} else {
		// must be an existing file
		path, err = resolveFile(t.WS, filePath)
		if err != nil {
			return nil, err
		}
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

func (t *EditFileTool) mustAbsAndRel(rel string) (string, string) {
	abs, err := t.WS.JoinRel(rel)
	if err != nil {
		panic(fmt.Errorf("invalid workspace-relative path %q: %w", rel, err))
	}

	return abs, rel
}

func computeDiff(relPath, oldContent, newContent string) string {
	dmp := diffmatchpatch.New()
	diffs := dmp.DiffMain(oldContent, newContent, false)
	dmp.DiffCleanupSemantic(diffs)
	patches := dmp.PatchMake(oldContent, newContent, diffs)

	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", relPath, relPath)
	b.WriteString(dmp.PatchToText(patches))
	return b.String()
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
