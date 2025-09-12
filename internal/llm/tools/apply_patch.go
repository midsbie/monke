package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*ApplyPatchTool)(nil)

// ApplyPatchTool implements patch application
type ApplyPatchTool struct{}

func (t *ApplyPatchTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("APPLY_PATCH", "Apply unified diff; prefer dry_run first.",
		map[string]*schema.ParameterInfo{
			"patch":   str("Unified diff", true),
			"dry_run": boolean("Preview without writing", false),
			"intent":  str("Human-oriented purpose", false),
		},
		map[string]any{"sideEffects": "fs", "requires": "branch", "max_patch_bytes": 200000},
	)
}

func (t *ApplyPatchTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	patch := GetString(args, "patch", "")
	if patch == "" {
		return &ToolResult{Error: fmt.Errorf("patch parameter is required")}
	}

	dryRun := GetBool(args, "dry_run", false)
	intent := GetString(args, "intent", "")

	// Check patch size limit
	maxPatchBytes := 200000
	if len(patch) > maxPatchBytes {
		return &ToolResult{
			Error: fmt.Errorf("patch too large: %d bytes (max: %d)", len(patch), maxPatchBytes),
		}
	}

	if strings.TrimSpace(patch) == "" {
		return &ToolResult{
			Error: fmt.Errorf("patch cannot be empty"),
		}
	}

	// Get current working directory
	cwd, err := os.Getwd()
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("failed to get working directory: %w", err),
		}
	}

	// Build patch command arguments
	args_patch := []string{"-p1"}
	if dryRun {
		args_patch = append(args_patch, "--dry-run")
	}

	// Create patch command
	cmd := exec.CommandContext(ctx, "patch", args_patch...)
	cmd.Dir = cwd
	cmd.Stdin = strings.NewReader(patch)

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
			if dryRun {
				resultMsg = fmt.Sprintf("Dry run failed (exit code %d):\n%s", exitCode, string(output))
			}

			return &ToolResult{
				Error: fmt.Errorf(resultMsg),
			}
		}

		return &ToolResult{
			Error: fmt.Errorf("failed to execute patch command: %w\nOutput: %s", err, string(output)),
		}
	}

	// Prepare result message
	resultMsg := string(output)
	if strings.TrimSpace(resultMsg) == "" {
		if dryRun {
			resultMsg = "Dry run completed successfully - patch would apply cleanly"
		} else {
			resultMsg = "Patch applied successfully"
		}
	}

	if intent != "" {
		if dryRun {
			resultMsg = fmt.Sprintf("Dry run for: %s\n\n%s", intent, resultMsg)
		} else {
			resultMsg = fmt.Sprintf("Applied patch for: %s\n\n%s", intent, resultMsg)
		}
	}

	return &ToolResult{
		Content:       resultMsg,
		IsTerminating: false,
	}
}
