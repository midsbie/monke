package tools

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"

	"github.com/cloudwego/eino/schema"
	utf8util "github.com/midsbie/monke/internal/utf8util"
	"github.com/midsbie/monke/internal/workspace"
)

// TODO: make configurable
// hard cap to prevent runaway responses
const maxBytes = 32 * 1024

var _ ToolProvider = (*ReadFileTool)(nil)

type ReadFileTool struct{ WS *workspace.Workspace }

type readFileArgs struct {
	relPath string
	absPath string
	line    int
	window  int
}

func (t *ReadFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo(
		"READ_FILE",
		`
Read file contents, optionally returning a small line window around a 1-based line.

You should use this tool when you have a specific path and need the file contents or a narrow
snippet.

Avoid this tool if:
- you've already seen the file contents or you've recently edited it with EDIT_FILE.
- you don't know the file path: use FIND_FILES/GREP_REPO first.`,
		map[string]*schema.ParameterInfo{
			"path":   str("The path to the file to read", true),
			"line":   integer("1-based line number to center a window around; 0 or omit to read from start (capped)", false),
			"window": integer("Number of lines to include before and after `line` (symmetric). Requires line > 0.", false),
		},
		nil,
	)
}

func (t *ReadFileTool) IsInternal() bool  { return false }
func (t *ReadFileTool) HumanName() string { return "Read file" }

func (t *ReadFileTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	path := escapePath(va.absPath)

	if va.line < 1 {
		return fmt.Sprintf("head -c %d %s", maxBytes, path), nil
	} else if va.window < 1 {
		return fmt.Sprintf("sed -n '%dp' %s", va.line, path), nil
	}

	start := va.line - va.window
	if start < 1 {
		start = 1
	}

	end := va.line + va.window
	return fmt.Sprintf("sed -n '%d,%dp' %s", start, end, path), nil
}

func (t *ReadFileTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	var data []byte
	if va.line < 1 {
		data, err = readCapped(va.absPath, maxBytes)
		if err != nil {
			return &ToolResult{Error: fmt.Errorf("failed to read file: %w", err)}
		}
	} else {
		data, err = readLineWindow(va.absPath, va.line, va.window)
		if err != nil {
			return &ToolResult{Error: err}
		}

		// Window output can still explode if window is large; cap anyway.
		trunc, wasTrunc := truncateUTF8(data, maxBytes)
		if wasTrunc {
			data = append(trunc, []byte(fmt.Sprintf("\n\n[output truncated to %d bytes]", maxBytes))...)
		} else {
			data = trunc
		}
		return &ToolResult{Content: fence(va.relPath, string(data)), IsTerminating: false}
	}

	// Non-window read: already capped, but ensure valid UTF-8 termination note if needed
	trunc, wasTrunc := truncateUTF8(data, maxBytes)
	if wasTrunc {
		trunc = append(trunc, []byte(fmt.Sprintf("\n\n[output truncated to %d bytes]", maxBytes))...)
	}

	return &ToolResult{Content: fence(va.relPath, string(trunc)), IsTerminating: false}
}

func fence(path string, content string) string {
	return fmt.Sprintf("%s:\n```\n%s\n```", path, content)
}

func (t *ReadFileTool) validateAndNormalizeArgs(args *Args) (*readFileArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	path, err := args.RequiredString("path")
	if err != nil {
		return nil, err
	}

	absPath, err := t.WS.Sanitize(path)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("cannot access file: %w", err)
	}

	if info.IsDir() {
		return nil, fmt.Errorf("path is a directory, not a file: %s", path)
	}

	line := args.Int("line", 0)
	window := args.Int("window", 0)

	if line < 0 {
		return nil, fmt.Errorf("line must be >= 0 (1-based; 0 to disable)")
	}

	if window < 0 {
		return nil, fmt.Errorf("window must be >= 0")
	}

	if line == 0 && args.Has("window") {
		// Explicit but meaningless without a line
		return nil, fmt.Errorf("window requires line > 0")
	}

	return &readFileArgs{
		relPath: path,
		absPath: absPath,
		line:    line,
		window:  window,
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
