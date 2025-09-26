package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/rs/zerolog/log"
)

// TODO: make configurable
const maxResults = 1000

var _ ToolProvider = (*FindFilesTool)(nil)

// FindFilesTool implements file searching functionality
type FindFilesTool struct{ WS *workspace.Workspace }

type findFilesArgs struct {
	absRoot   string
	nameGlob  string
	pathRegex string
	fileType  string
}

// ToolInfo returns the schema information for the FIND_FILES tool
func (t *FindFilesTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("FIND_FILES",
		`
Locate paths by name glob and/or regex over full path, filtering by type.

Use this tool when:
- you are looking for specific files (e.g. by pattern like *.go).
- want files/dirs without reading content.

Avoid this tool when:
- searching for text/content: use GREP_REPO instead.
`,
		map[string]*schema.ParameterInfo{
			"root":       str("The directory to search in; defaults to workspace root", false),
			"name_glob":  str("Glob pattern to match file names against", false),
			"path_regex": str("Regex pattern to match full file paths against", false),
			"type":       str("Filter by file type: file|dir|symlink", false),
		},
		nil,
	)
}

func (t *FindFilesTool) IsInternal() bool  { return false }
func (t *FindFilesTool) HumanName() string { return "Find files" }

func (t *FindFilesTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	cmd, _, err := t.buildCmd(ctx, va)
	if err != nil {
		return "", err
	}

	// Build the shell command representation
	cmdArgs := cmd.Args[1:] // Skip "find" command name
	shell := "find " + strings.Join(cmdArgs, " ")

	if va.pathRegex != "" {
		shell += fmt.Sprintf(" | grep -E %s", escapePath(va.pathRegex))
	}

	return shell, nil
}

// Run executes the file finding operation
func (t *FindFilesTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	cmd, _, err := t.buildCmd(ctx, va)
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Execute find command
	output, err := cmd.Output()
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("find command failed: %w", err),
		}
	}

	result := string(output)
	lines := strings.Split(strings.TrimSpace(result), "\n")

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
			return &ToolResult{
				Error: fmt.Errorf("invalid path regex: %w", err),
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
		log.Debug().Int("found", len(filteredLines)).
			Int("max_results", maxResults).
			Msg("FindFilesTool results before truncation")

		filteredLines = filteredLines[:maxResults]
		filteredLines = append(filteredLines, fmt.Sprintf("... (results truncated to %d entries)", maxResults))
	}

	finalResult := strings.Join(filteredLines, "\n")
	if finalResult == "" {
		finalResult = "No files found matching the criteria."
	}

	return &ToolResult{
		Content:       finalResult,
		IsTerminating: false,
	}
}

func (t *FindFilesTool) validateAndNormalizeArgs(args *Args) (*findFilesArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	root := args.String("root", t.WS.Root)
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

	// Sanitize root within workspace
	absRoot, err := t.WS.Sanitize(root)
	if err != nil {
		return nil, fmt.Errorf("invalid root path: %w", err)
	}

	if _, err := os.Stat(absRoot); err != nil {
		return nil, fmt.Errorf("cannot access root path: %w", err)
	}

	return &findFilesArgs{
		absRoot:   absRoot,
		nameGlob:  nameGlob,
		pathRegex: pathRegex,
		fileType:  fileType,
	}, nil
}

func (t *FindFilesTool) buildCmd(ctx context.Context, va *findFilesArgs) (*exec.Cmd, string, error) {
	// Build find command
	findArgs := []string{va.absRoot}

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
	cmd := exec.CommandContext(ctx, "find", findArgs...)
	return cmd, shell, nil
}
