package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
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
Create a new workspace-relative file with the given content.

Behavior:
- Creates a brand-new file at a workspace-relative path with the specified content.
- Fails if the target file already exists or is a directory.
- Fails if content is empty/whitespace-only or exceeds the maximum write size.
- Creates parent directories under the workspace if needed.

Use When:
- Creating a new file that does not yet exist in the workspace.
- Seeding initial content for a new source, config, or doc file.

Avoid When:
- Modifying, overwriting, or appending to existing files (use EDIT_FILE instead).
- Creating temporary files outside the workspace or using absolute paths.
- Generating large build artifacts that should be produced by build tools.`,
			map[string]*schema.ParameterInfo{
				"path":    str("Workspace-relative path to the file to create", true),
				"content": str("Exact literal content for the new file, including all whitespace and newlines", true),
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

func (t *CreateFileTool) Describe(args *Args) (*ToolDescription, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return nil, err
	}

	rel := va.path.Rel()
	title := fmt.Sprintf("Create %s", rel)

	pt, err := t.buildPreview(va)
	if err != nil {
		return nil, err
	}

	locs := []types.ToolLocation{
		{Path: rel},
	}

	return &ToolDescription{
		Title:     title,
		Kind:      types.ToolKindEdit,
		Preview:   pt,
		Locations: locs,
	}, nil
}

// buildPreview computes and returns the diff that would result from running the tool.
func (t *CreateFileTool) buildPreview(va *createArgs) (string, error) {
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
		DisplayMode:   types.ToolDisplaySummaryWithSnippet,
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
