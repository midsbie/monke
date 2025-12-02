package tools

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"log/slog"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/execx"
)

// TODO: make this configurable
const defaultTimeoutSec = 180

var noOutputProduced = strings.TrimSpace(`
The command completed successfully (exit code 0) but produced no capturable stdout/stderr output.

This can be normal for commands that only report errors or write artifacts without printing anything
(for example, "go build ./..." on success).

Other possible explanations include:
- Non-interactive execution: no TTY and stdin is closed; commands that key off isatty(0) or consume
  stdin emit nothing (for example, "git shortlog -sn" requires an explicit revision like "HEAD" here).
- Output was redirected to a pager or to files/sockets by the program.
- The program exited before flushing output or buffered everything.
- Environment/working directory mismatch or missing dependencies.

If you expected textual output, you may need to adjust the command (for example, add verbose flags) and try again.`)

var _ Provider = (*RunCommandTool)(nil)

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
Execute a single, non-interactive shell command inside the current workspace sandbox.

Behavior:
- Runs the command via 'sh -c' inside the workspace, optionally with a workspace-relative working directory.
- Commands never run under a TTY; no PTY is allocated.
- stdin is not attached; interactive prompts, REPLs, or pager-driven commands will not behave as
  they would in a terminal.
- Uses a fixed timeout (~%d seconds); long-running or hanging commands will be terminated.
- Large outputs are capped; a "%s" suffix will indicate clipping.

Use When:
- The task is to run project tooling such as compile, test, lint, format, static analysis, or VCS inspection
  (for example, 'go', 'npm', 'git') that cannot be accomplished with any of the more specific tools
  (READ_FILE, EDIT_FILE, CREATE_FILE, FIND_FILES, LIST_DIR, GREP_REPO).
- You need a one-off, non-interactive command whose effects are confined to the current workspace.

Avoid When:
- The same goal can be achieved using the dedicated filesystem or search tools instead of shell commands.
- The command requires a TTY, interactivity, background daemons, or long-running watches (for example, REPLs, editors, 'tail -f').
- The command would perform destructive operations (for example, 'rm -rf', 'git reset --hard') or has network
  side-effects beyond the repository, unless the user has explicitly requested it.

Authorization:
- You MUST provide the primary program name in 'executable' (for example, "git", "go", "npm"). This is used
  for policy/allow-list checks and UI only; execution always uses 'command'. Do not pass
  shells/wrappers (for example, "bash", "sudo") unless they are the actual target binary.
- Examples:
  * command="cd src && go test ./..." -> executable="go"
  * command="ENV=1 npm run build" -> executable="npm"
`, defaultTimeoutSec, execx.PrefixTruncated)

	return &RunCommandTool{
		WS: ws,
		toolInfo: makeToolInfo("RUN_COMMAND",
			description,
			map[string]*schema.ParameterInfo{
				"command":    str("Full non-interactive shell command to run, executed via 'sh -c'. Include any 'cd', env assignments, control operators (&&, |), and arguments in a single line.", true),
				"executable": str("Primary program/binary invoked by 'command' without path or args (for example, 'go' for 'cd src && go test ./...'). Used only for authorization/policy and UI display; execution always uses 'command'.", true),
				"workdir":    str("Optional workspace-relative working directory for the command; omit to run from the workspace root. Must resolve to an existing directory inside the workspace.", false),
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

func (t *RunCommandTool) Describe(args *Args) (*ToolDescription, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return nil, err
	}

	rel := va.workdir.Rel()
	title := "Run command"
	if !t.WS.IsRoot(va.workdir) {
		if rel == "" {
			rel = "."
		}
		title = fmt.Sprintf("Run command in %s", rel)
	}

	pt := t.buildPreview(va)

	locs := []types.ToolLocation(nil)
	if rel != "" {
		locs = []types.ToolLocation{{Path: rel}}
	}

	return &ToolDescription{
		Title:     title,
		Kind:      types.ToolKindExecute,
		Preview:   pt,
		Locations: locs,
	}, nil
}

// SubjectVariant implements tools.SubjectProvider to return the declared
// executable as the variant for policy/remember decisions. When missing,
// no subject variant is provided to avoid brittle parsing.
func (t *RunCommandTool) SubjectVariant(args *Args) (string, bool) {
	exe := strings.TrimSpace(args.String("executable", ""))
	if exe == "" {
		return "", false
	}

	// Normalize: lowercase and strip any path just in case
	exe = strings.ToLower(exe)
	if idx := strings.LastIndexAny(exe, "/\\"); idx >= 0 {
		exe = exe[idx+1:]
	}
	return exe, true
}

func (t *RunCommandTool) buildPreview(va *runCommandArgs) string {
	if t.WS.IsRoot(va.workdir) {
		return va.command
	}

	// Show relative path for cleaner preview
	relPath := va.workdir.Rel()
	if relPath == "" {
		relPath = "."
	} else if strings.HasPrefix(relPath, "/") {
		relPath = "." + relPath
	}
	return fmt.Sprintf("cd %s && %s", relPath, va.command)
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

	rawOutput := result.Combined
	var output string
	if rawOutput == "" && err == nil {
		output = noOutputProduced
	} else {
		output = rawOutput
	}

	// Log all output
	slog.Debug("Command execution completed",
		"command", va.command,
		"workdir", va.workdir.Abs(),
		"success", err == nil,
		"exit_code", result.ExitCode,
		"duration", result.Duration)
	slog.Debug(output, "command", va.command)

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

	summary := ""
	if rawOutput == "" {
		summary = "Command completed successfully (no output)"
	}

	return ToolSuccess{
		Content:       output,
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"exit_code": 0},
		DisplayMode:   types.ToolDisplaySummaryWithSnippet,
	}
}

func (t *RunCommandTool) validateAndNormalizeArgs(args *Args) (*runCommandArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	// Purposely not requiring or validating string parameter `executable`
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
