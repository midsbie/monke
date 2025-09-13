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
)

var _ ToolProvider = (*FindFilesTool)(nil)

// FindFilesTool implements file searching functionality
type FindFilesTool struct{ WS *workspace.Workspace }

// ToolInfo returns the schema information for the FIND_FILES tool
func (t *FindFilesTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("FIND_FILES", "Locate paths by name glob and/or regex over full path; filter by type.",
		map[string]*schema.ParameterInfo{
			"root":        str("The directory to search in; defaults to workspace root", false),
			"name_glob":   str("Glob pattern to match file names against", false),
			"path_regex":  str("Regex pattern to match full file paths against", false),
			"type":        str("Filter by file type: file|dir|symlink", false),
			"max_results": integer("Limit output to first N results", false),
		},
		map[string]any{
			"use_when":   []string{"know patterns like **/*.go", "want files/dirs without reading content"},
			"avoid_when": []string{"need text/content search (use GREP_REPO)"},
		},
	)
}

// Run executes the file finding operation
func (t *FindFilesTool) Run(ctx context.Context, args *Args) *ToolResult {
	// Sanitize root within workspace
	if t.WS == nil {
		return &ToolResult{Error: fmt.Errorf("workspace not configured")}
	}

	root := args.String("root", t.WS.Root)
	nameGlob := args.String("name_glob", "")
	pathRegex := args.String("path_regex", "")
	fileType := args.String("type", "")
	maxResults := args.Int("max_results", 0)

	absRoot, err := t.WS.Sanitize(root)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("invalid root path: %w", err),
		}
	}

	if _, err := os.Stat(absRoot); err != nil {
		return &ToolResult{
			Error: fmt.Errorf("cannot access root path: %w", err),
		}
	}

	// Build find command
	findArgs := []string{absRoot}

	// Add type filter
	if fileType != "" {
		switch fileType {
		case "file":
			findArgs = append(findArgs, "-type", "f")
		case "dir":
			findArgs = append(findArgs, "-type", "d")
		case "symlink":
			findArgs = append(findArgs, "-type", "l")
		default:
			return &ToolResult{
				Error: fmt.Errorf("invalid type: %s (must be file, dir, or symlink)", fileType),
			}
		}
	}

	// Add name glob pattern
	if nameGlob != "" {
		findArgs = append(findArgs, "-name", nameGlob)
	}

	// Execute find command
	cmd := exec.CommandContext(ctx, "find", findArgs...)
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
	if pathRegex != "" {
		regex, err := regexp.Compile(pathRegex)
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
	if maxResults > 0 && len(filteredLines) > maxResults {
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
