package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
)

var _ ToolProvider = (*RunCommandTool)(nil)

const defaultTimeoutSec = 180

// RunCommandTool implements sandboxed command execution
type RunCommandTool struct{ WS *workspace.Workspace }

func (t *RunCommandTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("RUN_COMMAND", "Execute whitelisted dev commands inside workspace (build/test/format/basic shell tools).",
		map[string]*schema.ParameterInfo{
			"argv": obj("Full command arguments array", true, map[string]*schema.ParameterInfo{
				"items": strArray("Command and arguments as array", true),
			}),
			"workdir": str("Working directory within workspace", false),
			"env":     obj("Environment variables from restricted set", false, map[string]*schema.ParameterInfo{}),
		},
		map[string]any{
			"use_when": []string{"must compile, run tests, lint, or inspect via CLI (go, npm, git, etc.)"},
			// TODO: currently not specifying what consistutes "external side effects" or what is "whitelisted"
			"avoid_when": []string{"command isn't whitelisted", "commands with external side effects beyond repo"},
		},
	)
}

func (t *RunCommandTool) Run(ctx context.Context, args *Args) *ToolResult {
	// Extract command arguments using the special argv structure
	argv, ok := args.Argv("argv")
	if !ok || len(argv) == 0 {
		return &ToolResult{Error: fmt.Errorf("argv parameter is required and must contain at least one command")}
	}

	workdir := args.String("workdir", "")
	if t.WS == nil {
		return &ToolResult{Error: fmt.Errorf("workspace not configured")}
	}

	// Whitelist check
	whitelist := []string{"go", "npm", "pnpm", "yarn", "pytest", "node", "deno", "make", "git", "ls", "cat", "head", "tail", "grep", "find", "wc", "sort", "uniq"}
	command := argv[0]

	if !slices.Contains(whitelist, command) {
		return &ToolResult{
			Error: fmt.Errorf("command '%s' is not whitelisted. Allowed commands: %v", command, whitelist),
		}
	}

	// Set up working directory (default to workspace root)
	cmdWorkdir := workdir
	if cmdWorkdir == "" {
		cmdWorkdir = t.WS.Root
	} else {
		sanitized, err := t.WS.Sanitize(cmdWorkdir)
		if err != nil {
			return &ToolResult{Error: fmt.Errorf("invalid working directory: %w", err)}
		}
		cmdWorkdir = sanitized
	}

	// Check if working directory exists
	if _, err := os.Stat(cmdWorkdir); err != nil {
		return &ToolResult{
			Error: fmt.Errorf("working directory does not exist: %s", cmdWorkdir),
		}
	}

	// Create command with timeout
	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(defaultTimeoutSec)*time.Second)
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
	envMap := args.StringMap("env")
	// TODO: make this user-configurable
	safeEnvKeys := []string{"NODE_ENV", "GOOS", "GOARCH", "CGO_ENABLED", "TEST_TIMEOUT"}
	for key, value := range envMap {
		if slices.Contains(safeEnvKeys, key) {
			cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", key, value))
		}
	}

	// Basic argv absolute-path guard: reject absolute args outside workspace
	for _, tok := range argv[1:] {
		if strings.HasPrefix(tok, string(os.PathSeparator)) {
			if _, err := t.WS.Sanitize(tok); err != nil {
				return &ToolResult{Error: fmt.Errorf("absolute path argument escapes workspace: %s", tok)}
			}
		}
	}

	// Execute the command
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	if err != nil {
		// Check for timeout
		if cmdCtx.Err() == context.DeadlineExceeded {
			return &ToolResult{
				Content: fmt.Sprintf("Command timed out after %d seconds.\nPartial output:\n%s", defaultTimeoutSec, outputStr),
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
