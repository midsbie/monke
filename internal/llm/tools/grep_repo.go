package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*GrepRepoTool)(nil)

// GrepRepoTool implements repository text searching functionality
type GrepRepoTool struct{}

// ToolInfo returns the schema information for the GREP_REPO tool
func (t *GrepRepoTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("GREP_REPO", "Search text across repo.",
		map[string]*schema.ParameterInfo{
			"root":           str("Search root", true),
			"pattern":        str("Needle (literal or regex)", true),
			"regex":          boolean("Interpret pattern as regex", false),
			"case_sensitive": boolean("Case sensitive match", false),
			"globs":          strArray("Limit to file globs", false),
			"max_matches":    integer("Limit", false),
		},
		map[string]any{"idempotent": true, "readOnly": true},
	)
}

// Run executes the repository grep operation
func (t *GrepRepoTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	root := GetString(args, "root", "")
	if root == "" {
		return &ToolResult{
			Error: fmt.Errorf("root parameter is required"),
		}
	}

	pattern := GetString(args, "pattern", "")
	if pattern == "" {
		return &ToolResult{
			Error: fmt.Errorf("pattern parameter is required"),
		}
	}

	// Extract optional parameters
	isRegex := GetBool(args, "regex", false)
	caseSensitive := GetBool(args, "case_sensitive", false)
	globs := GetStringSlice(args, "globs", nil)
	maxMatches := GetInt(args, "max_matches", 0)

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

	// Try ripgrep first, fall back to grep
	var cmd *exec.Cmd
	var cmdName string

	// Check if rg (ripgrep) is available
	if _, err := exec.LookPath("rg"); err == nil {
		cmdName = "rg"
		cmd = t.buildRipgrepCommand(ctx, absRoot, pattern, isRegex, caseSensitive, globs, maxMatches)
	} else {
		cmdName = "grep"
		cmd = t.buildGrepCommand(ctx, absRoot, pattern, isRegex, caseSensitive, globs, maxMatches)
	}

	output, err := cmd.Output()
	if err != nil {
		// grep returns non-zero exit code when no matches found, which is not an error
		if exitError, ok := err.(*exec.ExitError); ok && exitError.ExitCode() == 1 {
			return &ToolResult{
				Content:       "No matches found.",
				IsTerminating: false,
			}
		}
		return &ToolResult{
			Error: fmt.Errorf("%s command failed: %w", cmdName, err),
		}
	}

	result := string(output)
	if strings.TrimSpace(result) == "" {
		result = "No matches found."
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}

// buildRipgrepCommand builds a ripgrep (rg) command
func (t *GrepRepoTool) buildRipgrepCommand(ctx context.Context, root, pattern string, isRegex, caseSensitive bool, globs []string, maxMatches int) *exec.Cmd {
	args := []string{"-n", "--color", "never"} // line numbers, no color

	if !caseSensitive {
		args = append(args, "-i")
	}

	if !isRegex {
		args = append(args, "-F") // fixed string, not regex
	}

	if maxMatches > 0 {
		args = append(args, "-m", fmt.Sprintf("%d", maxMatches))
	}

	// Add glob patterns
	for _, glob := range globs {
		args = append(args, "-g", glob)
	}

	args = append(args, pattern, root)
	return exec.CommandContext(ctx, "rg", args...)
}

// buildGrepCommand builds a traditional grep command
func (t *GrepRepoTool) buildGrepCommand(ctx context.Context, root, pattern string, isRegex, caseSensitive bool, globs []string, maxMatches int) *exec.Cmd {
	args := []string{"-rn"} // recursive, line numbers

	if !caseSensitive {
		args = append(args, "-i")
	}

	if !isRegex {
		args = append(args, "-F") // fixed string, not regex
	}

	if maxMatches > 0 {
		args = append(args, "-m", fmt.Sprintf("%d", maxMatches))
	}

	// For traditional grep, we need to handle globs differently
	// This is a simplified approach - for full glob support, we'd need to use find + grep
	if len(globs) > 0 {
		// Use first glob pattern as include filter (simplified)
		args = append(args, "--include="+globs[0])
	}

	args = append(args, pattern, root)
	return exec.CommandContext(ctx, "grep", args...)
}
