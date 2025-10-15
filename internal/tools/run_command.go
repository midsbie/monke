package tools

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/execx"
	"github.com/rs/zerolog/log"
)

// TODO: make this configurable
const defaultTimeoutSec = 180

var noOutputProduced = strings.TrimSpace(`
The command ran but produced no capturable output.

Possible causes:
- Non-interactive execution: no TTY and stdin is closed; commands that key off isatty(0) or consume
  stdin emit nothing (e.g., "git shortlog -sn" requires an explicit revision like "HEAD" here).
- Incorrect or incomplete command line.
- Output was redirected to a pager or to files/sockets by the program.
- The program exited before flushing output or buffered everything.
- Environment/working directory mismatch or missing dependencies.

You may need to adjust the command and try again.`)

var _ ToolProvider = (*RunCommandTool)(nil)

// RunCommandTool implements sandboxed command execution
type RunCommandTool struct {
	WS       *workspace.Workspace
	toolInfo *schema.ToolInfo
}

type runCommandArgs struct {
	command string
	workdir workspace.Path
}

// NewRunCommandTool creates a new RunCommandTool with cached schema
func NewRunCommandTool(ws *workspace.Workspace) *RunCommandTool {
	description := fmt.Sprintf(`
Execute commands inside workspace.

You should use this tool if you must compile, run tests, lint, or inspect via CLI (go, npm, git,
etc.)

You should NOT use this tool to run commands that produce external side effects beyond the
repository.

Execution notes:
- Commands never run under a TTY; no PTY is allocated.
- stdin is not attached; interactive prompts, REPLs, or pager-driven commands will not behave as
  they would in a terminal.
- Large outputs are capped; a "%s" suffix will indicate clipping.
`, execx.PrefixTruncated)

	return &RunCommandTool{
		WS: ws,
		toolInfo: makeToolInfo("RUN_COMMAND",
			description,
			map[string]*schema.ParameterInfo{
				"command": str("Command to run", true),
				"workdir": str("Working directory within workspace (defaults to root)", false),
			},
			nil,
		),
	}
}

func (t *RunCommandTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *RunCommandTool) Name() string               { return t.toolInfo.Name }
func (t *RunCommandTool) HumanName() string          { return "Run command" }
func (t *RunCommandTool) IsInternal() bool           { return false }
func (t *RunCommandTool) IsSafe() bool               { return false }

func (t *RunCommandTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	if t.WS.IsRoot(va.workdir) {
		return va.command, nil
	}

	// Show relative path for cleaner preview
	relPath := va.workdir.Rel()
	if relPath == "" {
		relPath = "."
	} else if strings.HasPrefix(relPath, "/") {
		relPath = "." + relPath
	}
	return fmt.Sprintf("cd %s && %s", relPath, va.command), nil
}

func (t *RunCommandTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	// Check if working directory exists
	if ok, err := t.WS.IsDir(va.workdir); err != nil {
		return ToolFailure{
			Err: fmt.Errorf("error determining working directory (%s): %w", va.workdir, err),
		}
	} else if !ok {
		return ToolFailure{
			Err: fmt.Errorf("working directory is not a directory: %s", va.workdir),
		}
	}

	// Create command with timeout
	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(defaultTimeoutSec)*time.Second)
	defer cancel()

	// Set minimal, safe environment
	// TODO: make this extensible and configurable
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"USER=" + os.Getenv("USER"),
		"EDITOR=dumb",
		"NO_COLOR=1",
		"DEBIAN_FRONTEND=noninteractive",
		"LANG=en_US.UTF-8",
		"LC_ALL=en_US.UTF-8",
	}

	// Execute the command using execx
	result, err := execx.RunShell(cmdCtx, va.command, func(s *execx.Spec) {
		s.Dir = va.workdir.Abs()
		s.Env = env
	})

	output := result.Combined
	if output == "" {
		output = noOutputProduced
	}

	// Log all output
	log.Debug().
		Str("command", va.command).
		Str("workdir", va.workdir.Abs()).
		Bool("success", err == nil).
		Int("exit_code", result.ExitCode).
		Dur("duration", result.Duration).
		Msg("Command execution completed")
	log.Debug().Str("command", va.command).Msg(output)

	if err != nil {
		// Check for timeout
		if result.TimedOut {
			content := fmt.Sprintf("Command timed out after %d seconds.\n\n%s",
				defaultTimeoutSec, output)
			return ToolFailure{
				Err:            fmt.Errorf("command timed out"),
				PartialContent: content,
				Summary:        "Command timed out",
			}
		}

		// For non-zero exit codes, include output but also return error
		if result.ExitCode != 0 && result.ExitCode != -1 {
			content := fmt.Sprintf("Command failed with exit code %d.\n\n%s",
				result.ExitCode, output)
			return ToolFailure{
				Err:            fmt.Errorf("command failed with exit code %d", result.ExitCode),
				PartialContent: content,
				Summary:        fmt.Sprintf("Command failed (exit %d)", result.ExitCode),
			}
		}

		content := fmt.Sprintf("Failed to execute command: %v\n\n%s", err, output)
		return ToolFailure{
			Err:            fmt.Errorf("failed to execute command: %w", err),
			PartialContent: content,
			Summary:        "Command execution failed",
		}
	}

	content := fmt.Sprintf("Command completed successfully: %s", va.command)
	if !t.WS.IsRoot(va.workdir) {
		content += fmt.Sprintf(" (in %s)", va.workdir.Rel())
	}

	content += "\n\n" + output

	summary := fmt.Sprintf("Ran: %s", va.command)
	if len(summary) > 50 {
		summary = summary[:47] + "..."
	}

	return ToolSuccess{
		Content:       content,
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"exit_code": 0},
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

	cmdWorkdir, err := (func() (workspace.Path, error) {
		if workdir == "" {
			return t.WS.Root(), nil
		}
		p, err := t.WS.Resolve(workdir)
		if err != nil {
			return workspace.Path{}, fmt.Errorf("invalid working directory: %w", err)
		}
		return p, nil
	})()
	if err != nil {
		return nil, err
	}

	return &runCommandArgs{
		command: command,
		workdir: cmdWorkdir,
	}, nil
}
