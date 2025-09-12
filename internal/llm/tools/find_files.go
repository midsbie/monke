package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*FindFilesTool)(nil)

// FindFilesTool implements file searching functionality
type FindFilesTool struct{}

// ToolInfo returns the schema information for the FIND_FILES tool
func (t *FindFilesTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("FIND_FILES", "Find files by glob/regex/type.",
		map[string]*schema.ParameterInfo{
			"root":        str("Search root", true),
			"name_glob":   str("Glob like **/*.go", false),
			"path_regex":  str("Path regex", false),
			"type":        str("file|dir|symlink", false),
			"max_results": integer("Limit", false),
		},
		map[string]any{"idempotent": true, "readOnly": true},
	)
}

// Run executes the file finding operation
func (t *FindFilesTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	root := GetString(args, "root", "")
	if root == "" {
		return &ToolResult{
			Error: fmt.Errorf("root parameter is required"),
		}
	}

	// Extract optional parameters
	nameGlob := GetString(args, "name_glob", "")
	pathRegex := GetString(args, "path_regex", "")
	fileType := GetString(args, "type", "")
	maxResults := GetInt(args, "max_results", 0)

	// Validate root path
	absRoot, err := filepath.Abs(root)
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
