package tools

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"unicode/utf8"

	"github.com/midsbie/monke/internal/workspace"
)

var truncFooterRe = regexp.MustCompile(`\n\n\[output truncated to \d+ bytes\]$`)

func newTempWorkspace(t *testing.T) *workspace.Workspace {
	t.Helper()
	root := t.TempDir()
	return &workspace.Workspace{Root: root}
}

func writeFile(t *testing.T, dir, rel string, data []byte) string {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return full
}

func TestRun_Errors_WhenPathMissing(t *testing.T) {
	tool := &ReadFileTool{WS: newTempWorkspace(t)}
	res := tool.Run(context.Background(), NewArgs(map[string]any{}))
	if res == nil || res.Error == nil || res.Content != "" {
		t.Fatalf("expected error for missing path, got: %+v", res)
	}
}

func TestRun_Errors_WhenWorkspaceNil(t *testing.T) {
	tool := &ReadFileTool{WS: nil}
	res := tool.Run(context.Background(), NewArgs(map[string]any{"path": "x.txt"}))
	if res == nil || res.Error == nil || res.Content != "" {
		t.Fatalf("expected error for nil workspace, got: %+v", res)
	}
}

func TestRun_Errors_WhenFileDoesNotExist(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	res := tool.Run(context.Background(), NewArgs(map[string]any{"path": "nope.txt"}))
	if res == nil || res.Error == nil {
		t.Fatalf("expected cannot access file error, got: %+v", res)
	}
}

func TestRun_Errors_WhenPathIsDirectory(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	// Create a directory "some/dir"
	dirPath := filepath.Join(ws.Root, "some", "dir")
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	res := tool.Run(context.Background(), NewArgs(map[string]any{"path": "some/dir"}))
	if res == nil || res.Error == nil {
		t.Fatalf("expected directory error, got: %+v", res)
	}
}

func TestRun_Errors_WhenLineParamsNegative(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	writeFile(t, ws.Root, "f.txt", []byte("a\nb\nc\n"))
	res := tool.Run(context.Background(), NewArgs(map[string]any{
		"path":       "f.txt",
		"start_line": -1.0, // JSON numbers decode as float64 via Args.Int
		"end_line":   2.0,
	}))
	if res == nil || res.Error == nil {
		t.Fatalf("expected negative line params error, got: %+v", res)
	}
}

func TestRun_Errors_WhenStartProvidedWithoutEnd(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	writeFile(t, ws.Root, "f.txt", []byte("a\nb\nc\n"))
	res := tool.Run(context.Background(), NewArgs(map[string]any{
		"path":       "f.txt",
		"start_line": 1.0,
	}))
	if res == nil || res.Error == nil {
		t.Fatalf("expected 'end_line required' error, got: %+v", res)
	}
}

func TestRun_Errors_WhenEndProvidedWithoutStart(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	writeFile(t, ws.Root, "f.txt", []byte("a\nb\nc\n"))
	res := tool.Run(context.Background(), NewArgs(map[string]any{
		"path":     "f.txt",
		"end_line": 2.0,
	}))
	if res == nil || res.Error == nil {
		t.Fatalf("expected 'start_line required' error, got: %+v", res)
	}
}

func TestRun_Errors_WhenEndBeforeStart(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	writeFile(t, ws.Root, "f.txt", []byte("a\nb\nc\n"))
	res := tool.Run(context.Background(), NewArgs(map[string]any{
		"path":       "f.txt",
		"start_line": 3.0,
		"end_line":   2.0,
	}))
	if res == nil || res.Error == nil {
		t.Fatalf("expected 'end_line must be >= start_line' error, got: %+v", res)
	}
}

func TestRun_Errors_WhenStartBeyondEOF(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	writeFile(t, ws.Root, "f.txt", []byte("a\nb\nc\n"))
	res := tool.Run(context.Background(), NewArgs(map[string]any{
		"path":       "f.txt",
		"start_line": 10.0,
		"end_line":   12.0,
	}))
	if res == nil || res.Error == nil {
		t.Fatalf("expected 'start_line beyond EOF' error, got: %+v", res)
	}
}

func TestRun_Success_ReadWholeFile_NoTruncation(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	data := []byte("line1\nline2\nline3")
	writeFile(t, ws.Root, "file.txt", data)

	res := tool.Run(context.Background(), NewArgs(map[string]any{"path": "file.txt"}))
	if res == nil || res.Error != nil {
		t.Fatalf("unexpected error: %+v", res)
	}
	if res.IsTerminating {
		t.Fatalf("IsTerminating should be false")
	}
	if res.Content != string(data) {
		t.Fatalf("content mismatch: got %q want %q", res.Content, string(data))
	}
	// Ensure there is no truncation footer
	if len(res.Content) >= len("\n\n[output truncated") && containsTruncationFooter(res.Content) {
		t.Fatalf("did not expect truncation footer")
	}
}

func TestRun_Success_ReadLineRange_InclusiveEnd(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}
	// Note trailing newline to create empty last line edge
	writeFile(t, ws.Root, "f.txt", []byte("a\nb\nc\n"))

	res := tool.Run(context.Background(), NewArgs(map[string]any{
		"path":       "f.txt",
		"start_line": 2.0,
		"end_line":   3.0, // inclusive per ToolInfo description
	}))
	if res == nil || res.Error != nil {
		t.Fatalf("unexpected error: %+v", res)
	}
	if res.Content != "b\nc" {
		t.Fatalf("range slice mismatch: got %q want %q", res.Content, "b\nc")
	}
}

func TestRun_Truncates_WhenOverMaxBytes_AndMaintainsValidUTF8(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}

	// Build content: (maxBytes-1) 'A's + start of a 3-byte rune '€' repeated
	// so that the cut happens in the middle of a multi-byte sequence.
	prefix := make([]byte, maxBytes-1)
	for i := range prefix {
		prefix[i] = 'A'
	}
	// '€' in UTF-8 is 0xE2 0x82 0xAC
	euro := []byte("€")
	content := append(prefix, euro...)           // now length = maxBytes-1 + 3
	content = append(content, []byte("TAIL")...) // additional bytes that will be dropped by truncation

	writeFile(t, ws.Root, "big.txt", content)
	res := tool.Run(context.Background(), NewArgs(map[string]any{"path": "big.txt"}))
	if res == nil || res.Error != nil {
		t.Fatalf("unexpected error: %+v", res)
	}
	if !containsTruncationFooter(res.Content) {
		t.Fatalf("expected truncation footer in content")
	}
	// Split into payload + footer
	payload, _ := splitPayloadFooter(res.Content)
	if len([]byte(payload)) > maxBytes {
		t.Fatalf("payload length exceeds maxBytes: %d > %d", len([]byte(payload)), maxBytes)
	}
	// Ensure payload is valid UTF-8 after trimming partial rune
	if !utf8.ValidString(payload) {
		t.Fatalf("payload is not valid UTF-8")
	}
	// Ensure payload prefix is the expected 'A's (length >= maxBytes-1 trimmed to maxBytes)
	if len(payload) == 0 || payload[0] != 'A' {
		t.Fatalf("unexpected payload prefix")
	}
}

func TestRun_NoTruncation_WhenExactlyMaxBytes(t *testing.T) {
	ws := newTempWorkspace(t)
	tool := &ReadFileTool{WS: ws}

	buf := make([]byte, maxBytes)
	for i := range buf {
		buf[i] = 'x'
	}
	writeFile(t, ws.Root, "exact.txt", buf)
	res := tool.Run(context.Background(), NewArgs(map[string]any{"path": "exact.txt"}))
	if res == nil || res.Error != nil {
		t.Fatalf("unexpected error: %+v", res)
	}
	if containsTruncationFooter(res.Content) {
		t.Fatalf("did not expect truncation footer for exactly maxBytes")
	}
	if len(res.Content) != len(buf) {
		t.Fatalf("content length mismatch: %d vs %d", len(res.Content), len(buf))
	}
	if !utf8.ValidString(res.Content) {
		t.Fatalf("content should remain valid UTF-8")
	}
}

func containsTruncationFooter(s string) bool {
	return truncFooterRe.MatchString(s)
}

func splitPayloadFooter(s string) (payload, footer string) {
	loc := truncFooterRe.FindStringIndex(s)
	if loc == nil {
		return s, ""
	}
	return s[:loc[0]], s[loc[0]:]
}
