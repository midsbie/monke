gpackage tools

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"

	"github.com/cloudwego/eino/schema"
	utf8util "github.com/midsbie/monke/internal/utf8util"
	"github.com/midsbie/monke/internal/workspace"
)

var _ ToolProvider = (*ReadFileTool)(nil)

// hard cap to prevent runaway responses
const maxBytes = 32 * 1024

type ReadFileTool struct{ WS *workspace.Workspace }

func (t *ReadFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo(
		"READ_FILE",
		"Read file contents. Optionally return a small line window around a 1-based line.",
		map[string]*schema.ParameterInfo{
			"path":   str("The path to the file to read", true),
			"line":   integer("1-based line number to center a window around; 0 or omit to read from start (capped)", false),
			"window": integer("Number of lines to include before and after `line` (symmetric). Requires line > 0.", false),
		},
		map[string]any{
			"use_when": []string{"have a specific path and need the file or a narrow snippet",			},
			"avoid_when": []string{"don’t know the file path; use FIND_FILES/GREP_REPO first",			},
		},
	)
}

func (t *ReadFileTool) Run(ctx context.Context, args *Args) *ToolResult {
	path, err := args.RequiredString("path")
	if err != nil {
		return &ToolResult{Error: err}
	}

	if t.WS == nil {
		return &ToolResult{Error: fmt.Errorf("workspace not configured")}
	}

	absPath, err := t.WS.Sanitize(path)
	if err != nil {
		return &ToolResult{Error: fmt.Errorf("invalid path: %w", err)}
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return &ToolResult{Error: fmt.Errorf("cannot access file: %w", err)}
	}

	if info.IsDir() {
		return &ToolResult{Error: fmt.Errorf("path is a directory, not a file: %s", path)}
	}

	line, window, err := normalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	var data []byte
	if line <= 0 {
		data, err = readCapped(absPath, maxBytes)
		if err != nil {
			return &ToolResult{Error: fmt.Errorf("failed to read file: %w", err)}
		}
	} else {
		data, err = readLineWindow(absPath, line, window)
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
		return &ToolResult{Content: string(data), IsTerminating: false}
	}

	// Non-window read: already capped, but ensure valid UTF-8 termination note if needed
	trunc, wasTrunc := truncateUTF8(data, maxBytes)
	if wasTrunc {
		trunc = append(trunc, []byte(fmt.Sprintf("\n\n[output truncated to %d bytes]", maxBytes))...)
	}

	return &ToolResult{Content: string(trunc), IsTerminating: false}
}

func normalizeArgs(a *Args) (line int, window int, err error) {
	// Prefer new names
	line = a.Int("line", 0)
	window = a.Int("window", 0)

	if line < 0 {
		return 0, 0, fmt.Errorf("line must be >= 0 (1-based; 0 to disable)")
	}

	if window < 0 {
		return 0, 0, fmt.Errorf("window must be >= 0")
	}

	if line == 0 && a.Has("window") {
		// Explicit but meaningless without a line
		return 0, 0, fmt.Errorf("window requires line > 0")
	}

	return line, window, nil
}

func readCapped(path string, cap int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Read cap+1 to decide whether to show truncation note later
	var buf bytes.Buffer
	lr := &io.LimitedReader{R: f, N: int64(cap) + 1}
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
	lo := line - 1 - window
	if lo < 0 {
		lo = 0
	}
	hi := line - 1 + window + 1
	if hi > len(rows) {
		hi = len(rows)
	}
	return bytes.Join(rows[lo:hi], []byte{'\n'}), nil
}

func truncateUTF8(b []byte, cap int) ([]byte, bool) {
	if len(b) <= cap {
		// Still ensure valid UTF-8
		return utf8util.TrimToValidUTF8(b), false
	}
	out := utf8util.TrimToValidUTF8(b[:cap])
	return out, true
}
