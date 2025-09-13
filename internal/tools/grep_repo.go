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

var _ ToolProvider = (*GrepRepoTool)(nil)

// GrepRepoTool implements repository text searching functionality
type GrepRepoTool struct{ WS *workspace.Workspace }

// ToolInfo returns the schema information for the GREP_REPO tool
func (t *GrepRepoTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("GREP_REPO", "Fast text search across repo using rg (fallback to grep).",
		map[string]*schema.ParameterInfo{
			"root":           str("The directory to search in; defaults to workspace root", false),
			"pattern":        str("The regular expression pattern to search for in file contents", true),
			"regex":          boolean("Enable regex mode where pattern is interpreted as regex", false),
			"case_sensitive": boolean("Enable case sensitive search", false),
			"globs":          strArray("Array of glob patterns to filter files", false),
			"max_matches":    integer("Limit output to first N matches", false),
		},
		map[string]any{
			"use_when":   []string{"need to find symbol/strings and approximate line numbers before READ_FILE"},
			"avoid_when": []string{"searching purely by filename/path", "reading large file contents wholesale"},
		},
	)
}

// Run executes the repository grep operation
func (t *GrepRepoTool) Run(ctx context.Context, args *Args) *ToolResult {
	// Sanitize root within workspace
	if t.WS == nil {
		return &ToolResult{Error: fmt.Errorf("workspace not configured")}
	}

	root := args.String("root", t.WS.Root)

	pattern, err := args.RequiredString("pattern")
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Extract optional parameters
	isRegex := args.Bool("regex", false)
	caseSensitive := args.Bool("case_sensitive", false)
	globs := args.StringSlice("globs", nil)
	maxMatches := args.Int("max_matches", 0)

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
