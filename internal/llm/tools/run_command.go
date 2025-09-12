package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*RunCommandTool)(nil)

// RunCommandTool implements sandboxed command execution
type RunCommandTool struct{}

func (t *RunCommandTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("RUN_COMMAND", "Run a whitelisted command in a sandbox.",
		map[string]*schema.ParameterInfo{
			"argv": obj("Command argv", true, map[string]*schema.ParameterInfo{
				"items": strArray("argv list", true),
			}),
			"workdir":     str("Working directory", false),
			"timeout_sec": integer("Kill after N seconds", false),
			"env":         obj("Whitelisted env", false, map[string]*schema.ParameterInfo{}),
		},
		map[string]any{"sideEffects": "process", "whitelist": []string{"go", "npm", "pnpm", "yarn", "pytest", "node", "deno", "make"}},
	)
}

func (t *RunCommandTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	// Extract command arguments using the special argv structure
	argv, ok := GetArgvFromObject(args, "argv")
	if !ok || len(argv) == 0 {
		return &ToolResult{Error: fmt.Errorf("argv parameter is required and must contain at least one command")}
	}

	workdir := GetString(args, "workdir", "")
	timeoutSec := GetInt(args, "timeout_sec", 30)

	// Whitelist check
	whitelist := []string{"go", "npm", "pnpm", "yarn", "pytest", "node", "deno", "make", "git", "ls", "cat", "head", "tail", "grep", "find", "wc", "sort", "uniq"}
	command := argv[0]
	
	if !slices.Contains(whitelist, command) {
		return &ToolResult{
			Error: fmt.Errorf("command '%s' is not whitelisted. Allowed commands: %v", command, whitelist),
		}
	}

	// Set up working directory
	cmdWorkdir := workdir
	if cmdWorkdir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return &ToolResult{
				Error: fmt.Errorf("failed to get current working directory: %w", err),
			}
		}
		cmdWorkdir = cwd
	} else {
		absWorkdir, err := filepath.Abs(cmdWorkdir)
		if err != nil {
			return &ToolResult{
				Error: fmt.Errorf("invalid working directory: %w", err),
			}
		}
		cmdWorkdir = absWorkdir
	}

	// Check if working directory exists
	if _, err := os.Stat(cmdWorkdir); err != nil {
		return &ToolResult{
			Error: fmt.Errorf("working directory does not exist: %s", cmdWorkdir),
		}
	}

	// Create command with timeout
	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, argv[0], argv[1:]...)
	cmd.Dir = cmdWorkdir

	// Set minimal, safe environment
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"USER=" + os.Getenv("USER"),
		"LANG=en_US.UTF-8",
		"LC_ALL=en_US.UTF-8",
	}

	// Add any additional whitelisted environment variables from args
	envMap := GetStringMap(args, "env")
	safeEnvKeys := []string{"NODE_ENV", "GOOS", "GOARCH", "CGO_ENABLED", "TEST_TIMEOUT"}
	for key, value := range envMap {
		if slices.Contains(safeEnvKeys, key) {
			cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", key, value))
		}
	}

	// Execute the command
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	if err != nil {
		// Check for timeout
		if cmdCtx.Err() == context.DeadlineExceeded {
			return &ToolResult{
				Content: fmt.Sprintf("Command timed out after %d seconds.\nPartial output:\n%s", timeoutSec, outputStr),
				Error:   fmt.Errorf("command timed out"),
			}
		}

		// For non-zero exit codes, include output but also return error
		if exitError, ok := err.(*exec.ExitError); ok {
			return &ToolResult{
				Content: fmt.Sprintf("Command failed with exit code %d.\nOutput:\n%s", exitError.ExitCode(), outputStr),
				Error:   fmt.Errorf("command failed with exit code %d", exitError.ExitCode()),
			}
		}

		return &ToolResult{
			Error: fmt.Errorf("failed to execute command: %w\nOutput: %s", err, outputStr),
		}
	}

	// Success case
	result := fmt.Sprintf("Command completed successfully: %s", strings.Join(argv, " "))
	if workdir != "" {
		result += fmt.Sprintf(" (in %s)", workdir)
	}
	result += "\n\nOutput:\n" + outputStr

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}
