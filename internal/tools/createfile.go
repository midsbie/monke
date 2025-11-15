package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
)

var _ Provider = (*CreateFileTool)(nil)

// CreateFileTool creates new files with the given content.
// It fails if the file already exists.
type CreateFileTool struct {
	WS       *workspace.Workspace
	toolInfo *schema.ToolInfo
}

type createArgs struct {
	path      workspace.Path
	newString string
}

// NewCreateFileTool creates a new CreateFileTool with cached schema
func NewCreateFileTool(ws *workspace.Workspace) *CreateFileTool {
	return &CreateFileTool{
		WS: ws,
		toolInfo: makeToolInfo(
			"CREATE_FILE",
			`
Create a new file with the given content.

Behavior:
- Creates a new file with specified content.
- Fails if file already exists.
- Creates parent directories if needed.

Use When:
- Creating new files.

Avoid When:
- The file already exists.`,
			map[string]*schema.ParameterInfo{
				"path":    str("Workspace-relative path to the file to create", true),
				"content": str("Exact literal content for the new file", true),
			},
			nil,
		),
	}
}

func (t *CreateFileTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *CreateFileTool) Name() string               { return t.toolInfo.Name }
func (t *CreateFileTool) HumanName() string          { return "Create file" }
func (t *CreateFileTool) IsInternal() bool           { return false }
func (t *CreateFileTool) IsSafe() bool               { return false }

// PermissionText computes and returns the diff that would result from running the tool.
func (t *CreateFileTool) PermissionText(args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	_, exists, err := readFileText(va.path)
	if err != nil {
		return "", err
	}

	rel := va.path.Rel()
	if exists {
		return "", fmt.Errorf("file already exists: %s", rel)
	}

	return computeDiff(va.path, "", va.newString)
}

func (t *CreateFileTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	_, exists, err := readFileText(va.path)
	if err != nil {
		return ToolFailure{Err: err}
	}

	rel := va.path.Rel()
	if exists {
		return ToolFailure{Err: fmt.Errorf("file already exists: %s", rel)}
	} else if len(va.newString) > maxWriteSize {
		return ToolFailure{Err: fmt.Errorf(
			"content too large: %d bytes (max: %d)", len(va.newString), maxWriteSize)}
	} else if err := t.WS.MkdirParents(va.path); err != nil {
		return ToolFailure{Err: err}
	} else if err := os.WriteFile(va.path.Abs(), []byte(va.newString), 0o644); err != nil {
		return ToolFailure{Err: fmt.Errorf("failed to write new file: %w", err)}
	}

	diff, err := computeDiff(va.path, "", va.newString)
	if err != nil {
		return ToolFailure{Err: err}
	}

	lines := len(strings.Split(va.newString, "\n"))
	summary := fmt.Sprintf("Created %s (%d lines)", rel, lines)

	return ToolSuccess{
		Content:       fmt.Sprintf("Created new file: %s\n\n%s", rel, diff),
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"lines": lines},
	}
}

func (t *CreateFileTool) validateAndNormalizeArgs(args *Args) (*createArgs, error) {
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

	// allow non-existent targets; only disallow existing dirs
	path, err := t.WS.Resolve(filePath)
	if err != nil {
		return nil, err
	}

	if ok, err := t.WS.IsDir(path); err == nil && ok {
		return nil, fmt.Errorf("path is a directory: %s", path.Rel())
	}

	newString, err := args.RequiredString("content")
	if err != nil {
		return nil, err
	} else if strings.TrimSpace(newString) == "" {
		return nil, fmt.Errorf("content cannot be empty")
	}

	return &createArgs{
		path:      path,
		newString: normalizeLF(newString),
	}, nil
}
