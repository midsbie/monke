package tools

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"log/slog"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/execx"
)

// TODO: make configurable
const maxResults = 1000

var _ Provider = (*FindFilesTool)(nil)

// FindFilesTool implements file searching functionality
type FindFilesTool struct {
	WS       *workspace.Workspace
	toolInfo *schema.ToolInfo
}

type findFilesArgs struct {
	workdir   workspace.Path
	nameGlob  string
	pathRegex string
	fileType  string
}

// NewFindFilesTool creates a new FindFilesTool with cached schema
func NewFindFilesTool(ws *workspace.Workspace) *FindFilesTool {
	return &FindFilesTool{
		WS: ws,
		toolInfo: makeToolInfo("FIND_FILES",
			fmt.Sprintf(`
Locate paths by name glob and/or regex over full path, filtering by type.

Behavior:
- Searches under a workspace-relative root directory.
- Returns a list of matching paths, one per line.
- Applies all provided filters together: root + type + name_glob + path_regex.
- Limits results to a maximum of %d entries and appends a truncation note if exceeded.
- Supports filtering by entry type: file, dir, symlink.

Use When:
- You need to discover files or directories by name or path pattern (for example, all *.go files under a package).
- You want a list of candidate paths before reading or editing their contents.

Avoid When:
- Searching within file contents: use GREP_REPO instead.
- You already know the exact path and just need to list, read, or edit it: use LIST_DIR, READ_FILE, or EDIT_FILE instead.
- You need to follow non-workspace paths or search outside the current workspace.
`, maxResults),
			map[string]*schema.ParameterInfo{
				"root":       str("Workspace-relative directory to search from; omit or use \".\" to search from the workspace root.", false),
				"name_glob":  str("Optional shell-style glob matched against the basename (for example, \"*.go\", \"Dockerfile\").", false),
				"path_regex": str("Optional Go regular expression matched against each entry's full path (for example, \"internal/.+\\\\.go$\").", false),
				"type":       str("Optional filter by entry type: \"file\", \"dir\", or \"symlink\".", false),
			},
			nil,
		),
	}
}

func (t *FindFilesTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *FindFilesTool) Name() string               { return t.toolInfo.Name }
func (t *FindFilesTool) HumanName() string          { return "Find files" }
func (t *FindFilesTool) IsInternal() bool           { return false }
func (t *FindFilesTool) IsSafe() bool               { return true }

func (t *FindFilesTool) Describe(args *Args) (*ToolDescription, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return nil, err
	}

	root := va.workdir.Rel()
	if root == "" {
		root = "."
	}

	title := fmt.Sprintf("Find files in %s", root)
	pt, err := t.buildPreview(va)
	if err != nil {
		return nil, err
	}

	locs := []types.ToolLocation{
		{Path: root},
	}

	return &ToolDescription{
		Title:     title,
		Kind:      types.ToolKindSearch,
		Preview:   pt,
		Locations: locs,
	}, nil
}

func (t *FindFilesTool) buildPreview(va *findFilesArgs) (string, error) {
	_, shell, err := t.buildSpec(va)
	if err != nil {
		return "", err
	}

	if va.pathRegex != "" {
		shell += fmt.Sprintf(" | grep -E %s", escapePath(va.pathRegex))
	}

	return shell, nil
}

// Run executes the file finding operation
func (t *FindFilesTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	spec, _, err := t.buildSpec(va)
	if err != nil {
		return ToolFailure{Err: err}
	}

	// Execute find command
	result, err := execx.Run(ctx, spec)
	if err != nil {
		return ToolFailure{
			Err:            fmt.Errorf("find command failed: %w", err),
			PartialContent: result.Combined,
			Summary:        "File search failed",
		}
	}

	output := result.Combined
	lines := strings.Split(strings.TrimSpace(output), "\n")

	// Filter empty lines
	var filteredLines []string
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			filteredLines = append(filteredLines, line)
		}
	}

	// Apply path regex filter if specified
	if va.pathRegex != "" {
		regex, err := regexp.Compile(va.pathRegex)
		if err != nil {
			return ToolFailure{
				Err:     fmt.Errorf("invalid path regex: %w", err),
				Summary: "Invalid regex pattern",
			}
		}

		var regexFiltered []string
		for _, line := range filteredLines {
			if regex.MatchString(line) {
				regexFiltered = append(regexFiltered, line)
			}
		}
		filteredLines = regexFiltered
	}

	// Apply max_results limit
	if len(filteredLines) > maxResults {
		slog.Debug("FindFilesTool results before truncation",
			"found", len(filteredLines),
			"max_results", maxResults)

		filteredLines = filteredLines[:maxResults]
		filteredLines = append(filteredLines, fmt.Sprintf("... (results truncated to %d entries)", maxResults))
	}

	finalResult := strings.Join(filteredLines, "\n")
	if finalResult == "" {
		finalResult = "No files found matching the criteria."
	}

	count := len(filteredLines)
	summary := fmt.Sprintf("Found %d files", count)
	if count == 0 {
		summary = "No files found"
	} else if count >= maxResults {
		summary = fmt.Sprintf("Found %d files (truncated)", maxResults)
	}

	return ToolSuccess{
		Content:       finalResult,
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"files": count},
		DisplayMode:   types.ToolDisplaySummaryWithSnippet,
	}
}

func (t *FindFilesTool) validateAndNormalizeArgs(args *Args) (*findFilesArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	rootPath := args.String("root", ".")
	nameGlob := args.String("name_glob", "")
	pathRegex := args.String("path_regex", "")
	fileType := args.String("type", "")

	// Validate file type
	if fileType != "" {
		switch fileType {
		case "file", "dir", "symlink":
			// Valid types
		default:
			return nil, fmt.Errorf("invalid type: %s (must be file, dir, or symlink)", fileType)
		}
	}

	// Validate path regex if provided
	if pathRegex != "" {
		if _, err := regexp.Compile(pathRegex); err != nil {
			return nil, fmt.Errorf("invalid path regex: %w", err)
		}
	}

	workdir, err := resolveDir(t.WS, rootPath)
	if err != nil {
		return nil, err
	}

	return &findFilesArgs{
		workdir:   workdir,
		nameGlob:  nameGlob,
		pathRegex: pathRegex,
		fileType:  fileType,
	}, nil
}

func (t *FindFilesTool) buildSpec(va *findFilesArgs) (execx.Spec, string, error) {
	// Build find command
	findArgs := []string{va.workdir.Abs()}

	// Add type filter
	if va.fileType != "" {
		switch va.fileType {
		case "file":
			findArgs = append(findArgs, "-type", "f")
		case "dir":
			findArgs = append(findArgs, "-type", "d")
		case "symlink":
			findArgs = append(findArgs, "-type", "l")
		}
	}

	// Add name glob pattern
	if va.nameGlob != "" {
		findArgs = append(findArgs, "-name", va.nameGlob)
	}

	shell := "find " + strings.Join(findArgs, " ")
	spec := execx.Spec{
		Prog: "find",
		Args: findArgs,
		Mode: execx.Combine,
	}
	return spec, shell, nil
}
