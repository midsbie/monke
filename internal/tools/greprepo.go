package tools

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/execx"
)

// TODO: make configurable
const maxMatches = 1000

var _ Provider = (*GrepRepoTool)(nil)

// GrepRepoTool implements repository text searching functionality
type GrepRepoTool struct {
	WS       *workspace.Workspace
	toolInfo *schema.ToolInfo
}

type grepRepoArgs struct {
	workdir       workspace.Path
	pattern       string
	caseSensitive bool
	globs         []string
}

// NewGrepRepoTool creates a new GrepRepoTool with cached schema
func NewGrepRepoTool(ws *workspace.Workspace) *GrepRepoTool {
	return &GrepRepoTool{
		WS: ws,
		toolInfo: makeToolInfo("GREP_REPO", fmt.Sprintf(`
Fast text search across the current workspace using ripgrep (rg) when available, with grep as a fallback.

Behavior:
- Searches file contents under a workspace-relative root directory.
- Returns matching lines in "file:line:match" format suitable for follow-up READ_FILE calls.
- Supports case-sensitive search via a toggle.
- Supports glob patterns to include only specific files or directories.
- Limits results to the first %d matches and truncates any additional matches.

Use When:
- You need to find where a symbol or specific string appears and get approximate line numbers.
- You want to discover call sites or usages before editing.

Avoid When:
- Searching purely by filename or path (use FIND_FILES instead).
- Reading full file contents or larger snippets (use READ_FILE instead).
- Matching extremely broad patterns that would produce huge result sets if uncapped.`, maxMatches),
			map[string]*schema.ParameterInfo{
				"root":           str("Workspace-relative directory to search from; omit or use \".\" to search from the workspace root.", false),
				"pattern":        str("Required regular expression pattern to search for in file contents; treated as a regex, not a glob.", true),
				"case_sensitive": boolean("If true, match case exactly; if false (default), perform a case-insensitive search.", false),
				"globs":          strArray("Optional list of include globs to restrict which files are searched (for example, \"*.go\", \"cmd/**\").", false),
			},
			nil,
		),
	}
}

func (t *GrepRepoTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *GrepRepoTool) Name() string               { return t.toolInfo.Name }
func (t *GrepRepoTool) HumanName() string          { return "Grep repository" }
func (t *GrepRepoTool) IsInternal() bool           { return false }
func (t *GrepRepoTool) IsSafe() bool               { return true }

func (t *GrepRepoTool) Describe(args *Args) (*ToolDescription, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return nil, err
	}

	root := va.workdir.Rel()
	if root == "" {
		root = "."
	}

	title := fmt.Sprintf("Search for %q in %s", va.pattern, root)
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

func (t *GrepRepoTool) buildPreview(va *grepRepoArgs) (string, error) {
	// Check if rg (ripgrep) is available
	var spec execx.Spec
	if _, err := exec.LookPath("rg"); err == nil {
		spec, err = t.buildRipgrepSpec(va)
		if err != nil {
			return "", err
		}
	} else {
		spec, err = t.buildGrepSpec(va)
		if err != nil {
			return "", err
		}
	}

	shell := spec.Prog + strings.Join(spec.Args, " ")
	return shell, nil
}

// Run executes the repository grep operation
func (t *GrepRepoTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	// Try ripgrep first, fall back to grep
	var spec execx.Spec
	var cmdName string

	// Check if rg (ripgrep) is available
	if _, err := exec.LookPath("rg"); err == nil {
		cmdName = "rg"
		spec, err = t.buildRipgrepSpec(va)
		if err != nil {
			return ToolFailure{Err: fmt.Errorf("failed to build ripgrep command: %w", err)}
		}
	} else {
		cmdName = "grep"
		spec, err = t.buildGrepSpec(va)
		if err != nil {
			return ToolFailure{Err: fmt.Errorf("failed to build grep command: %w", err)}
		}
	}

	result, err := execx.Run(ctx, spec)
	if err != nil {
		// grep returns exit code 1 when no matches found, which is not an error
		if result.ExitCode == 1 {
			return ToolSuccess{
				Content:       "No matches found.",
				IsTerminating: false,
				Summary:       "No matches found",
				Metrics:       map[string]int{"matches": 0},
				DisplayMode:   types.ToolDisplaySummaryOnly,
			}
		}
		return ToolFailure{
			Err:            fmt.Errorf("%s command failed: %w", cmdName, err),
			PartialContent: result.Combined,
			Summary:        "Search failed",
		}
	}

	output := strings.TrimSpace(result.Combined)
	if output == "" {
		output = "No matches found."
	}

	// Count matches (lines in output)
	matches := 0
	if output != "No matches found." {
		matches = len(strings.Split(output, "\n"))
	}

	summary := fmt.Sprintf("Found %d matches", matches)
	if matches == 0 {
		summary = "No matches found"
	}

	return ToolSuccess{
		Content:       output,
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"matches": matches},
		DisplayMode:   types.ToolDisplaySummaryWithSnippet,
	}
}

func (t *GrepRepoTool) validateAndNormalizeArgs(args *Args) (*grepRepoArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	rootPath := args.String("root", ".")

	pattern, err := args.RequiredString("pattern")
	if err != nil {
		return nil, err
	}

	// Extract optional parameters
	caseSensitive := args.Bool("case_sensitive", false)
	globs := args.StringSlice("globs", nil)

	workdir, err := resolveDir(t.WS, rootPath)
	if err != nil {
		return nil, err
	}

	return &grepRepoArgs{
		workdir:       workdir,
		pattern:       pattern,
		caseSensitive: caseSensitive,
		globs:         globs,
	}, nil
}

// buildRipgrepSpec builds a ripgrep (rg) command spec
func (t *GrepRepoTool) buildRipgrepSpec(va *grepRepoArgs) (execx.Spec, error) {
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

	args = append(args, "--", va.pattern, va.workdir.Abs())

	spec := execx.Spec{
		Prog: "rg",
		Args: args,
		Mode: execx.Combine,
	}
	return spec, nil
}

// buildGrepSpec builds a traditional grep command spec
func (t *GrepRepoTool) buildGrepSpec(va *grepRepoArgs) (execx.Spec, error) {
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
	args = append(args, "-e", va.pattern, "--", va.workdir.Abs())

	spec := execx.Spec{
		Prog: "grep",
		Args: args,
		Mode: execx.Combine,
	}
	return spec, nil
}
