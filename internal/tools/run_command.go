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

type runCommandArgs struct {
	argv    []string
	workdir string
}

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
		},
		map[string]any{
			"use_when": []string{"must compile, run tests, lint, or inspect via CLI (go, npm, git, etc.)"},
			// TODO: currently not specifying what consistutes "external side effects" or what is "whitelisted"
			"avoid_when": []string{"command isn't whitelisted", "commands with external side effects beyond repo"},
		},
	)
}

func (t *RunCommandTool) IsInternal() bool  { return false }
func (t *RunCommandTool) HumanName() string { return "Run command" }

func (t *RunCommandTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	cmdStr := strings.Join(va.argv, " ")
	if va.workdir != t.WS.Root {
		// Show relative path for cleaner preview
		relPath := strings.TrimPrefix(va.workdir, t.WS.Root)
		if relPath == "" {
			relPath = "."
		} else if strings.HasPrefix(relPath, "/") {
			relPath = "." + relPath
		}
		return fmt.Sprintf("cd %s && %s", escapePath(relPath), cmdStr), nil
	}
	return cmdStr, nil
}

func (t *RunCommandTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	// Check if working directory exists
	if _, err := os.Stat(va.workdir); err != nil {
		return &ToolResult{
			Error: fmt.Errorf("working directory does not exist: %s", va.workdir),
		}
	}

	// Create command with timeout
	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(defaultTimeoutSec)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, va.argv[0], va.argv[1:]...)
	cmd.Dir = va.workdir

	// Set minimal, safe environment
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"USER=" + os.Getenv("USER"),
		"LANG=en_US.UTF-8",
		"LC_ALL=en_US.UTF-8",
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
	result := fmt.Sprintf("Command completed successfully: %s", strings.Join(va.argv, " "))
	if va.workdir != t.WS.Root {
		result += fmt.Sprintf(" (in %s)", va.workdir)
	}
	result += "\n\nOutput:\n" + outputStr

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}

func (t *RunCommandTool) validateAndNormalizeArgs(args *Args) (*runCommandArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	// Extract command arguments using the special argv structure
	argv, ok := args.Argv("argv")
	if !ok || len(argv) == 0 {
		return nil, fmt.Errorf("argv parameter is required and must contain at least one command")
	}

	workdir := args.String("workdir", "")

	// Whitelist check
	whitelist := []string{"go", "npm", "pnpm", "yarn", "pytest", "node", "deno", "make", "git", "ls", "cat", "head", "tail", "grep", "find", "wc", "sort", "uniq"}
	command := argv[0]

	if !slices.Contains(whitelist, command) {
		return nil, fmt.Errorf("command '%s' is not whitelisted. Allowed commands: %v", command, whitelist)
	}

	// Set up working directory (default to workspace root)
	cmdWorkdir := workdir
	if cmdWorkdir == "" {
		cmdWorkdir = t.WS.Root
	} else {
		sanitized, err := t.WS.Sanitize(cmdWorkdir)
		if err != nil {
			return nil, fmt.Errorf("invalid working directory: %w", err)
		}
		cmdWorkdir = sanitized
	}

	// Basic argv absolute-path guard: reject absolute args outside workspace
	for _, tok := range argv[1:] {
		if strings.HasPrefix(tok, string(os.PathSeparator)) {
			if _, err := t.WS.Sanitize(tok); err != nil {
				return nil, fmt.Errorf("absolute path argument escapes workspace: %s", tok)
			}
		}
	}

	return &runCommandArgs{
		argv:    argv,
		workdir: cmdWorkdir,
	}, nil
}
