package tools

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
)

// TODO: make configurable
const maxMatches = 1000

var _ ToolProvider = (*GrepRepoTool)(nil)

// GrepRepoTool implements repository text searching functionality
type GrepRepoTool struct{ WS *workspace.Workspace }

type grepRepoArgs struct {
	absRoot       string
	pattern       string
	caseSensitive bool
	globs         []string
}

// ToolInfo returns the schema information for the GREP_REPO tool
func (t *GrepRepoTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("GREP_REPO", "Fast text search across repo using rg (fallback to grep).",
		map[string]*schema.ParameterInfo{
			"root":           str("The directory to search in; defaults to workspace root", false),
			"pattern":        str("The regular expression pattern to search for in file contents", true),
			"case_sensitive": boolean("Enable case sensitive search", false),
			"globs":          strArray("Array of glob patterns to filter files", false),
		},
		map[string]any{
			"use_when":   []string{"need to find symbol/strings and approximate line numbers before READ_FILE"},
			"avoid_when": []string{"searching purely by filename/path", "reading large file contents wholesale"},
		},
	)
}

func (t *GrepRepoTool) IsInternal() bool  { return false }
func (t *GrepRepoTool) HumanName() string { return "Grep repository" }

func (t *GrepRepoTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	// Check if rg (ripgrep) is available
	var shell string
	if _, err := exec.LookPath("rg"); err == nil {
		_, shell, err = t.buildRipgrepCommand(ctx, va)
		if err != nil {
			return "", err
		}
	} else {
		_, shell, err = t.buildGrepCommand(ctx, va)
		if err != nil {
			return "", err
		}
	}

	return shell, nil
}

// Run executes the repository grep operation
func (t *GrepRepoTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Try ripgrep first, fall back to grep
	var cmd *exec.Cmd
	var cmdName string

	// Check if rg (ripgrep) is available
	if _, err := exec.LookPath("rg"); err == nil {
		cmdName = "rg"
		cmd, _, err = t.buildRipgrepCommand(ctx, va)
		if err != nil {
			return &ToolResult{Error: fmt.Errorf("failed to build ripgrep command: %w", err)}
		}
	} else {
		cmdName = "grep"
		cmd, _, err = t.buildGrepCommand(ctx, va)
		if err != nil {
			return &ToolResult{Error: fmt.Errorf("failed to build grep command: %w", err)}
		}
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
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
			Error: fmt.Errorf("%s command failed: %w; stderr: %s",
				cmdName, err, strings.TrimSpace(stderr.String())),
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

func (t *GrepRepoTool) validateAndNormalizeArgs(args *Args) (*grepRepoArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	root := args.String("root", t.WS.Root)

	pattern, err := args.RequiredString("pattern")
	if err != nil {
		return nil, err
	}

	// Extract optional parameters
	caseSensitive := args.Bool("case_sensitive", false)
	globs := args.StringSlice("globs", nil)

	// Sanitize root within workspace
	absRoot, err := t.WS.Sanitize(root)
	if err != nil {
		return nil, fmt.Errorf("invalid root path: %w", err)
	}

	if _, err := os.Stat(absRoot); err != nil {
		return nil, fmt.Errorf("cannot access root path: %w", err)
	}

	return &grepRepoArgs{
		absRoot:       absRoot,
		pattern:       pattern,
		caseSensitive: caseSensitive,
		globs:         globs,
	}, nil
}

// buildRipgrepCommand builds a ripgrep (rg) command
func (t *GrepRepoTool) buildRipgrepCommand(
	ctx context.Context, va *grepRepoArgs) (*exec.Cmd, string, error) {
	args := []string{"-n", "--color", "never"} // line numbers, no color

	if !va.caseSensitive {
		args = append(args, "-i")
	}

	args = append(args, "-m", fmt.Sprintf("%d", maxMatches))

	// Add glob patterns
	for _, g := range va.globs {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		args = append(args, "-g", g)
	}

	args = append(args, "--", va.pattern, va.absRoot)

	shell := "rg " + strings.Join(args, " ")
	cmd := exec.CommandContext(ctx, "rg", args...)
	return cmd, shell, nil
}

// buildGrepCommand builds a traditional grep command
func (t *GrepRepoTool) buildGrepCommand(
	ctx context.Context, va *grepRepoArgs) (*exec.Cmd, string, error) {
	args := []string{"-rnH"} // recursive, line numbers, always print filename

	if !va.caseSensitive {
		args = append(args, "-i")
	}

	args = append(args, "-m", fmt.Sprintf("%d", maxMatches))

	// Support multiple includes
	for _, g := range va.globs {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		args = append(args, "--include="+g)
	}

	// Use -e to ensure patterns starting with '-' are not parsed as flags
	args = append(args, "-e", va.pattern, "--", va.absRoot)

	shell := "grep " + strings.Join(args, " ")
	cmd := exec.CommandContext(ctx, "grep", args...)
	return cmd, shell, nil
}
