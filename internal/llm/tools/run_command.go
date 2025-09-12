package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*RunCommandTool)(nil)

// RunCommandTool implements sandboxed command execution
type RunCommandTool struct{}

func (t *RunCommandTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("RUN_COMMAND", "Run a whitelisted command in a sandbox.",
		map[string]*schema.ParameterInfo{
			"argv": obj("Command argv", true, map[string]*schema.ParameterInfo{
				"items": strArray("argv list", true),
			}),
			"workdir":     str("Working directory", false),
			"timeout_sec": integer("Kill after N seconds", false),
			"env":         obj("Whitelisted env", false, map[string]*schema.ParameterInfo{}),
		},
		map[string]any{"sideEffects": "process", "whitelist": []string{"go", "npm", "pnpm", "yarn", "pytest", "node", "deno", "make"}},
	)
}

func (t *RunCommandTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	argvRaw, ok := args["argv"]
	if !ok {
		return &ToolResult{Error: fmt.Errorf("argv parameter is required")}
	}

	// Extract command arguments
	var argv []string
	if argvMap, ok := argvRaw.(map[string]any); ok {
		if itemsRaw, exists := argvMap["items"]; exists {
			if itemsSlice, ok := itemsRaw.([]any); ok {
				for _, item := range itemsSlice {
					if itemStr, ok := item.(string); ok {
						argv = append(argv, itemStr)
					}
				}
			}
		}
	}

	if len(argv) == 0 {
		return &ToolResult{Error: fmt.Errorf("at least one command argument is required")}
	}

	workdir := ""
	if wd, exists := args["workdir"]; exists {
		if wdStr, ok := wd.(string); ok {
			workdir = wdStr
		}
	}

	timeout := 0
	if t, exists := args["timeout_sec"]; exists {
		if tf, ok := t.(float64); ok {
			timeout = int(tf)
		}
	}

	// TODO: Implement actual command execution
	result := fmt.Sprintf("Running command: %s", strings.Join(argv, " "))
	if workdir != "" {
		result += fmt.Sprintf(" in %s", workdir)
	}
	if timeout > 0 {
		result += fmt.Sprintf(" (timeout: %ds)", timeout)
	}

	return &ToolResult{Content: result, IsTerminating: false}
}
