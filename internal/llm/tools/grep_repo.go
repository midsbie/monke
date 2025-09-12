package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*GrepRepoTool)(nil)

// GrepRepoTool implements repository text searching functionality
type GrepRepoTool struct{}

// ToolInfo returns the schema information for the GREP_REPO tool
func (t *GrepRepoTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("GREP_REPO", "Search text across repo.",
		map[string]*schema.ParameterInfo{
			"root":           str("Search root", true),
			"pattern":        str("Needle (literal or regex)", true),
			"regex":          boolean("Interpret pattern as regex", false),
			"case_sensitive": boolean("Case sensitive match", false),
			"globs":          strArray("Limit to file globs", false),
			"max_matches":    integer("Limit", false),
		},
		map[string]any{"idempotent": true, "readOnly": true},
	)
}

// Run executes the repository grep operation
func (t *GrepRepoTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	root, ok := args["root"].(string)
	if !ok {
		return &ToolResult{
			Error: fmt.Errorf("root parameter must be a string"),
		}
	}

	pattern, ok := args["pattern"].(string)
	if !ok {
		return &ToolResult{
			Error: fmt.Errorf("pattern parameter must be a string"),
		}
	}

	// Extract optional parameters
	isRegex := false
	if r, exists := args["regex"]; exists {
		if rb, ok := r.(bool); ok {
			isRegex = rb
		}
	}

	caseSensitive := false
	if cs, exists := args["case_sensitive"]; exists {
		if csb, ok := cs.(bool); ok {
			caseSensitive = csb
		}
	}

	var globs []string
	if globsRaw, exists := args["globs"]; exists {
		if globsSlice, ok := globsRaw.([]any); ok {
			for _, g := range globsSlice {
				if gStr, ok := g.(string); ok {
					globs = append(globs, gStr)
				}
			}
		}
	}

	maxMatches := 0
	if mm, exists := args["max_matches"]; exists {
		if mmf, ok := mm.(float64); ok {
			maxMatches = int(mmf)
		}
	}

	// TODO: Implement actual grep logic
	result := fmt.Sprintf("Searching for '%s' in %s (regex: %t, case_sensitive: %t)",
		pattern, root, isRegex, caseSensitive)
	if len(globs) > 0 {
		result += fmt.Sprintf(" with globs: %v", globs)
	}
	if maxMatches > 0 {
		result += fmt.Sprintf(" (limit: %d)", maxMatches)
	}

	return &ToolResult{
		Content:       result,
		IsTerminating: false,
	}
}
