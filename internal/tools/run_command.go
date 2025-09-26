package tools

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/rs/zerolog/log"
)

type runCommandArgs struct {
	command string
	workdir string
}

var _ ToolProvider = (*RunCommandTool)(nil)

const defaultTimeoutSec = 180

// RunCommandTool implements sandboxed command execution
type RunCommandTool struct{ WS *workspace.Workspace }

func (t *RunCommandTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("RUN_COMMAND",
		`
Execute whitelisted dev commands inside workspace (build/test/format/basic shell tools).

You should use this tool if you must compile, run tests, lint, or inspect via CLI (go, npm, git,
etc.)

You should NOT use this tool to run commands that produce external side effects beyond the
repository."
`,
		map[string]*schema.ParameterInfo{
			"command": str("Command to run", true),
			"workdir": str("Working directory within workspace (defaults to root)", false),
		},
		nil,
	)
}

func (t *RunCommandTool) IsInternal() bool  { return false }
func (t *RunCommandTool) HumanName() string { return "Run command" }

func (t *RunCommandTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	if va.workdir != t.WS.Root {
		// Show relative path for cleaner preview
		relPath := strings.TrimPrefix(va.workdir, t.WS.Root)
		if relPath == "" {
			relPath = "."
		} else if strings.HasPrefix(relPath, "/") {
			relPath = "." + relPath
		}
		return fmt.Sprintf("cd %s && %s", escapePath(relPath), va.command), nil
	}
	return va.command, nil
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

	cmd := exec.CommandContext(cmdCtx, "sh", "-c", va.command)
	cmd.Dir = va.workdir

	// Set minimal, safe environment
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"USER=" + os.Getenv("USER"),
		"EDITOR=dumb",
		"GIT_PAGER=cat",
		"LANG=en_US.UTF-8",
		"LC_ALL=en_US.UTF-8",
	}

	// Capture stdout and stderr separately
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Execute the command
	err = cmd.Run()
	stdoutStr := stdout.String()
	stderrStr := stderr.String()

	// Log all output
	log.Debug().
		Str("command", va.command).
		Str("workdir", va.workdir).
		Bool("success", err == nil).
		Msg("Command execution completed")
	log.Debug().Str("command", va.command).Msg(stdoutStr)
	log.Debug().Str("command", va.command).Msg(stderrStr)

	if err != nil {
		// Check for timeout
		if cmdCtx.Err() == context.DeadlineExceeded {
			content := fmt.Sprintf("Command timed out after %d seconds.", defaultTimeoutSec)
			if stdoutStr != "" {
				content += "\n\nPartial stdout:\n" + stdoutStr
			}
			if stderrStr != "" {
				content += "\n\nPartial stderr:\n" + stderrStr
			}
			return &ToolResult{
				Content: content,
				Error:   fmt.Errorf("command timed out"),
			}
		}

		// For non-zero exit codes, include output but also return error
		if exitError, ok := err.(*exec.ExitError); ok {
			content := fmt.Sprintf("Command failed with exit code %d.", exitError.ExitCode())
			if stdoutStr != "" {
				content += "\n\nStdout:\n" + stdoutStr
			}
			if stderrStr != "" {
				content += "\n\nStderr:\n" + stderrStr
			}
			return &ToolResult{
				Content: content,
				Error:   fmt.Errorf("command failed with exit code %d", exitError.ExitCode()),
			}
		}

		content := fmt.Sprintf("Failed to execute command: %v", err)
		if stdoutStr != "" {
			content += "\n\nStdout:\n" + stdoutStr
		}
		if stderrStr != "" {
			content += "\n\nStderr:\n" + stderrStr
		}
		return &ToolResult{
			Content: content,
			Error:   fmt.Errorf("failed to execute command: %w", err),
		}
	}

	// Success case
	result := fmt.Sprintf("Command completed successfully: %s", va.command)
	if va.workdir != t.WS.Root {
		result += fmt.Sprintf(" (in %s)", va.workdir)
	}

	// Include both stdout and stderr in the result
	if stdoutStr != "" {
		result += "\n\nStdout:\n" + stdoutStr
	}
	if stderrStr != "" {
		result += "\n\nStderr:\n" + stderrStr
	}
	if stdoutStr == "" && stderrStr == "" {
		result += "\n\nNo output produced."
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}

func (t *RunCommandTool) validateAndNormalizeArgs(args *Args) (*runCommandArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	command, err := args.RequiredString("command")
	if err != nil {
		return nil, err
	}

	workdir := args.String("workdir", "")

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

	return &runCommandArgs{
		command: command,
		workdir: cmdWorkdir,
	}, nil
}
