package tools

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
	utf8util "github.com/midsbie/monke/internal/utf8util"
	"github.com/midsbie/monke/internal/workspace"
)

// TODO: make configurable
// hard cap to prevent runaway responses
const maxBytes = 32 * 1024

var _ Provider = (*ReadFileTool)(nil)

type ReadFileTool struct {
	WS       *workspace.Workspace
	toolInfo *schema.ToolInfo
}

type readFileArgs struct {
	path   workspace.Path
	line   int
	window int
}

// NewReadFileTool creates a new ReadFileTool with cached schema
func NewReadFileTool(ws *workspace.Workspace) *ReadFileTool {
	return &ReadFileTool{
		WS: ws,
		toolInfo: makeToolInfo(
			"READ_FILE",
			fmt.Sprintf(`
Read file contents from the current workspace, optionally returning a small line window around a 1-based line.

Behavior:
- Reads from a workspace-relative path that must refer to an existing regular file.
- Content read is always capped to a maximum of ~%d KiB.
- When "line" is 0 or omitted, returns content from the start of the file.
- When "line" > 0, returns a snippet window of lines around that line (controlled by "window").
- A truncation note is appended if the content is capped.
- Returns an error if the requested line is beyond EOF or if "window" is provided without a positive "line".

Use When:
- You know the path to a file and need its contents or a narrow snippet around a particular line (for example, after using GREP_REPO).
- You need precise local context to plan an EDIT_FILE change.

Avoid When:
- You are searching across files or patterns (use GREP_REPO instead).
- You need to discover files or directory structure (use FIND_FILES or LIST_DIR first).
- You already have sufficient recent context for the file and would just be re-reading large sections unnecessarily.`, maxBytes/1024),
			map[string]*schema.ParameterInfo{
				"path":   str("Workspace-relative path to an existing regular file to read; must not be absolute or a directory.", true),
				"line":   integer("Optional 1-based line number to center a snippet around; 0 or omit to read from the start (capped).", false),
				"window": integer("Optional number of lines to include before and after \"line\" (symmetric); requires line > 0. Use 0 to read only the specified line.", false),
			},
			nil,
		),
	}
}

func (t *ReadFileTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *ReadFileTool) Name() string               { return t.toolInfo.Name }
func (t *ReadFileTool) HumanName() string          { return "Read file" }
func (t *ReadFileTool) IsInternal() bool           { return false }
func (t *ReadFileTool) IsSafe() bool               { return true }

func (t *ReadFileTool) Describe(args *Args) (*ToolDescription, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return nil, err
	}

	rel := va.path.Rel()
	title := ""
	if va.line < 1 {
		title = fmt.Sprintf("Read %s", rel)
	} else {
		title = fmt.Sprintf("Read %s (around line %d)", rel, va.line)
	}

	pt, err := t.buildPreview(va)
	if err != nil {
		return nil, err
	}

	loc := types.ToolLocation{Path: rel}
	if va.line > 0 {
		loc.Line = va.line
	}

	return &ToolDescription{
		Title:     title,
		Kind:      types.ToolKindRead,
		Preview:   pt,
		Locations: []types.ToolLocation{loc},
	}, nil
}

func (t *ReadFileTool) buildPreview(va *readFileArgs) (string, error) {
	path := va.path.Rel()

	if va.line < 1 {
		return fmt.Sprintf("head -c %d %s", maxBytes, path), nil
	} else if va.window < 1 {
		return fmt.Sprintf("sed -n '%dp' %s", va.line, path), nil
	}

	start := max(1, va.line-va.window)
	end := va.line + va.window
	return fmt.Sprintf("sed -n '%d,%dp' %s", start, end, path), nil
}

func (t *ReadFileTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	var data []byte
	if va.line < 1 {
		data, err = readCapped(va.path.Abs(), maxBytes)
		if err != nil {
			return ToolFailure{Err: fmt.Errorf("failed to read file: %w", err)}
		}
	} else {
		data, err = readLineWindow(va.path.Abs(), va.line, va.window)
		if err != nil {
			return ToolFailure{Err: err}
		}

		// Window output can still explode if window is large; cap anyway.
		trunc, wasTrunc := truncateUTF8(data, maxBytes)
		if wasTrunc {
			data = append(trunc, []byte(fmt.Sprintf("\n\n[output truncated to %d bytes]", maxBytes))...)
		} else {
			data = trunc
		}

		lines := len(strings.Split(string(data), "\n"))
		summary := fmt.Sprintf("Read %d lines from %s (window around line %d)", lines, va.path.Rel(), va.line)
		if wasTrunc {
			summary = fmt.Sprintf("Read %s (window, truncated)", va.path.Rel())
		}

		return ToolSuccess{
			Content:       fence(va.path.Rel(), string(data)),
			IsTerminating: false,
			Summary:       summary,
			Metrics:       map[string]int{"lines": lines},
			DisplayMode:   types.ToolDisplaySummaryWithSnippet,
		}
	}

	// Non-window read: already capped, but ensure valid UTF-8 termination note if needed
	trunc, wasTrunc := truncateUTF8(data, maxBytes)
	if wasTrunc {
		trunc = append(trunc, []byte(fmt.Sprintf("\n\n[output truncated to %d bytes]", maxBytes))...)
	}

	lines := len(strings.Split(string(trunc), "\n"))
	summary := fmt.Sprintf("Read %d lines from %s", lines, va.path.Rel())
	if wasTrunc {
		summary = fmt.Sprintf("Read %s (truncated)", va.path.Rel())
	}

	return ToolSuccess{
		Content:       fence(va.path.Rel(), string(trunc)),
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"lines": lines},
		DisplayMode:   types.ToolDisplaySummaryOnly,
	}
}

func fence(path string, content string) string {
	return fmt.Sprintf("%s:\n```\n%s\n```", path, content)
}

func (t *ReadFileTool) validateAndNormalizeArgs(args *Args) (*readFileArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	pathArg, err := args.RequiredString("path")
	if err != nil {
		return nil, err
	}

	path, err := resolveFile(t.WS, pathArg)
	if err != nil {
		return nil, err
	}

	line := args.Int("line", 0)
	if line < 0 {
		return nil, fmt.Errorf("line must be >= 0 (1-based; 0 to disable)")
	}

	window := args.Int("window", 0)
	if window < 0 {
		return nil, fmt.Errorf("window must be >= 0")
	}

	if line == 0 && args.Has("window") {
		// Explicit but meaningless without a line
		return nil, fmt.Errorf("window requires line > 0")
	}

	return &readFileArgs{
		path:   path,
		line:   line,
		window: window,
	}, nil
}

func readCapped(path string, limit int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Read cap+1 to decide whether to show truncation note later
	var buf bytes.Buffer
	lr := &io.LimitedReader{R: f, N: int64(limit) + 1}
	if _, err := io.Copy(&buf, lr); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func readLineWindow(path string, line, window int) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Split using bytes to avoid string allocation and handle CRLF uniformly.
	rows := bytes.Split(data, []byte{'\n'})
	if line < 1 || line > len(rows) {
		return nil, fmt.Errorf("line beyond EOF")
	}

	lo := max(0, line-1-window)
	hi := min(len(rows), line-1+window+1)
	return bytes.Join(rows[lo:hi], []byte{'\n'}), nil
}

func truncateUTF8(b []byte, limit int) ([]byte, bool) {
	if len(b) <= limit {
		// Still ensure valid UTF-8
		return utf8util.TrimToValidUTF8(b), false
	}

	return utf8util.TrimToValidUTF8(b[:limit]), true
}
