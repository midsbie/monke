package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*ReadFileTool)(nil)

// ReadFileTool implements file reading functionality
type ReadFileTool struct{}

// ToolInfo returns the schema information for the READ_FILE tool
func (t *ReadFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("READ_FILE", "Read a file; prefer byte ranges for large files.",
		map[string]*schema.ParameterInfo{
			"path":       str("Repo-relative path", true),
			"byte_start": integer("Start offset", false),
			"byte_end":   integer("End offset (exclusive)", false),
		},
		map[string]any{"idempotent": true, "readOnly": true, "max_bytes": 200000},
	)
}

// Run executes the file reading operation
func (t *ReadFileTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	path := GetString(args, "path", "")
	if path == "" {
		return &ToolResult{
			Error: fmt.Errorf("path parameter is required"),
		}
	}

	// Extract optional byte range parameters
	byteStart := GetIntPtr(args, "byte_start")
	byteEnd := GetIntPtr(args, "byte_end")

	// Validate path
	absPath, err := filepath.Abs(path)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("invalid path: %w", err),
		}
	}

	// Check if file exists and is readable
	info, err := os.Stat(absPath)
	if err != nil {
		return &ToolResult{
			Error: fmt.Errorf("cannot access file: %w", err),
		}
	}

	if info.IsDir() {
		return &ToolResult{
			Error: fmt.Errorf("path is a directory, not a file: %s", path),
		}
	}

	// Read file content
	var data []byte
	maxBytes := 200000 // Limit from ToolInfo extra

	if byteStart == nil && byteEnd == nil {
		// Read entire file (up to max)
		data, err = os.ReadFile(absPath)
		if err != nil {
			return &ToolResult{
				Error: fmt.Errorf("failed to read file: %w", err),
			}
		}
		
		if len(data) > maxBytes {
			data = data[:maxBytes]
		}
	} else {
		// Read file with byte range
		file, err := os.Open(absPath)
		if err != nil {
			return &ToolResult{
				Error: fmt.Errorf("failed to open file: %w", err),
			}
		}
		defer file.Close()

		fileSize := info.Size()
		start := 0
		if byteStart != nil {
			start = *byteStart
		}
		
		end := int(fileSize)
		if byteEnd != nil {
			end = *byteEnd
		}

		// Validate range
		if start < 0 || end < start || start >= int(fileSize) {
			return &ToolResult{
				Error: fmt.Errorf("invalid byte range: start=%d, end=%d, file_size=%d", start, end, fileSize),
			}
		}

		// Limit to max bytes
		if end-start > maxBytes {
			end = start + maxBytes
		}

		length := end - start
		data = make([]byte, length)
		
		if _, err := file.ReadAt(data, int64(start)); err != nil {
			return &ToolResult{
				Error: fmt.Errorf("failed to read file range: %w", err),
			}
		}
	}

	// Check if content is valid UTF-8 text
	content := string(data)
	if !utf8.Valid(data) {
		return &ToolResult{
			Content: fmt.Sprintf("File %s contains binary data (showing first %d bytes as hex):\n%x", path, len(data), data),
			IsTerminating: false,
		}
	}

	// Add metadata if using byte range
	if byteStart != nil || byteEnd != nil {
		rangeInfo := fmt.Sprintf("[File: %s, bytes %d-%d]\n", path, 0, len(data))
		if byteStart != nil {
			rangeInfo = fmt.Sprintf("[File: %s, bytes %d-%d]\n", path, *byteStart, *byteStart+len(data))
		}
		content = rangeInfo + content
	} else {
		if len(data) == maxBytes && int64(len(data)) < info.Size() {
			content += fmt.Sprintf("\n\n[File truncated at %d bytes; original size: %d bytes]", maxBytes, info.Size())
		}
	}

	return &ToolResult{
		Content:       content,
		IsTerminating: false,
	}
}
