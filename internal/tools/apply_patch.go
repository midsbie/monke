package tools

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"syscall"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
)

var _ ToolProvider = (*ApplyPatchTool)(nil)

// ApplyPatchTool implements patch application
type ApplyPatchTool struct{ WS *workspace.Workspace }

type applyPatchArgs struct {
	patch  string
	intent string
}

func (t *ApplyPatchTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("APPLY_PATCH", `Apply unified diffs to the workspace.

Use when you are ready to propose deterministic changes as a patch.

You should NOT use this tool if:
- you're creating net-new files without diff context: use WRITE_FILE instead
- one or more paths are unknown: use appropriate tools to explore the repository first`,
		map[string]*schema.ParameterInfo{
			"patch":  str("The unified diff to apply", true),
			"intent": str("Human-readable description of the change purpose", false),
		},
		nil,
	)
}

func (t *ApplyPatchTool) IsInternal() bool  { return false }
func (t *ApplyPatchTool) HumanName() string { return "Apply patch" }

func (t *ApplyPatchTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	cmd := "patch -p1"
	if va.intent != "" {
		return fmt.Sprintf("# %s\n%s < <(echo %q)", va.intent, cmd, va.patch), nil
	}

	return fmt.Sprintf("%s < <(echo %q)", cmd, truncateForPreview(va.patch, 50)), nil
}

func (t *ApplyPatchTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Build patch command arguments
	args_patch := []string{"-p1"}

	// Create patch command
	cmd := exec.CommandContext(ctx, "patch", args_patch...)
	// Force patch to run within the workspace to avoid touching files outside
	cmd.Dir = t.WS.Root
	cmd.Stdin = strings.NewReader(va.patch)

	// Capture both stdout and stderr
	output, err := cmd.CombinedOutput()

	if err != nil {
		// Check if it's just a non-zero exit code
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode := -1
			if status, ok := exitError.Sys().(syscall.WaitStatus); ok {
				exitCode = status.ExitStatus()
			}

			resultMsg := fmt.Sprintf("Patch command failed (exit code %d):\n%s", exitCode, string(output))

			return &ToolResult{
				Error: errors.New(resultMsg),
			}
		}

		return &ToolResult{
			Error: fmt.Errorf("failed to execute patch command: %w\nOutput: %s", err, string(output)),
		}
	}

	// Prepare result message
	resultMsg := string(output)
	if strings.TrimSpace(resultMsg) == "" {
		resultMsg = "Patch applied successfully"
	}

	if va.intent != "" {
		resultMsg = fmt.Sprintf("Applied patch for: %s\n\n%s", va.intent, resultMsg)
	}

	return &ToolResult{
		Content:       resultMsg,
		IsTerminating: false,
	}
}

func (t *ApplyPatchTool) validateAndNormalizeArgs(args *Args) (*applyPatchArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	patch, err := args.RequiredString("patch")
	if err != nil {
		return nil, err
	}

	intent := args.String("intent", "")

	// Check patch size limit
	if len(patch) > maxWriteSize {
		return nil, fmt.Errorf("patch too large: %d bytes (max: %d)", len(patch), maxWriteSize)
	}

	if strings.TrimSpace(patch) == "" {
		return nil, fmt.Errorf("patch cannot be empty")
	}

	// Validate patch paths don't escape workspace
	if err := t.validatePatchPaths(patch); err != nil {
		return nil, err
	}

	return &applyPatchArgs{
		patch:  patch,
		intent: intent,
	}, nil
}

// validatePatchPaths scans a unified diff patch for file path headers and ensures
// that all referenced paths are workspace-relative (not absolute) and would
// resolve within the workspace root after sanitization.
func (t *ApplyPatchTool) validatePatchPaths(patch string) error {
	lines := strings.Split(patch, "\n")

	// Patterns to extract paths from typical diff headers
	rePlusMinus := regexp.MustCompile(`^(\+\+\+|---)\s+(\S+)`)
	reDiffGit := regexp.MustCompile(`^diff --git\s+a/(\S+)\s+b/(\S+)`)
	reRename := regexp.MustCompile(`^(rename|copy)\s+(from|to)\s+(\S+)`)

	var paths []string

	for _, line := range lines {
		if m := rePlusMinus.FindStringSubmatch(line); m != nil {
			p := m[2]
			if p != "/dev/null" {
				paths = append(paths, p)
			}
			continue
		}
		if m := reDiffGit.FindStringSubmatch(line); m != nil {
			// m[1] and m[2] are paths with a/ and b/ stripped by regex
			paths = append(paths, m[1], m[2])
			continue
		}
		if m := reRename.FindStringSubmatch(line); m != nil {
			paths = append(paths, m[3])
			continue
		}
	}

	for _, p := range paths {
		// Strip common prefixes
		if strings.HasPrefix(p, "a/") || strings.HasPrefix(p, "b/") {
			p = p[2:]
		}
		// Absolute paths are forbidden in patches
		if strings.HasPrefix(p, "/") {
			return fmt.Errorf("patch references absolute path outside workspace: %s", p)
		}
		// Sanitize within workspace
		if _, err := t.WS.JoinRel(p); err != nil {
			return fmt.Errorf("patch path escapes workspace: %s (%v)", p, err)
		}
	}

	return nil
}
