package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

// ExplainCodeTool implements code explanation functionality
type ExplainCodeTool struct{}

func (t *ExplainCodeTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("EXPLAIN_CODE", "Explain a small code snippet or answer a focused question.",
		map[string]*schema.ParameterInfo{
			"language": str("Language hint", false),
			"code":     str("Snippet to explain", true),
			"question": str("Specific question", false),
		},
		map[string]any{"idempotent": true, "readOnly": true, "max_chars": 8000},
	)
}

func (t *ExplainCodeTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	code, ok := args["code"].(string)
	if !ok {
		return &ToolResult{Error: fmt.Errorf("code parameter must be a string")}
	}

	language := ""
	if l, exists := args["language"]; exists {
		if lStr, ok := l.(string); ok {
			language = lStr
		}
	}

	question := ""
	if q, exists := args["question"]; exists {
		if qStr, ok := q.(string); ok {
			question = qStr
		}
	}

	result := fmt.Sprintf("Code explanation for %s code snippet", language)
	if question != "" {
		result += fmt.Sprintf(" (question: %s)", question)
	}
	result += fmt.Sprintf("\nCode:\n%s", code)

	return &ToolResult{Content: result, IsTerminating: false}
}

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
	if argvMap, ok := argvRaw.(map[string]interface{}); ok {
		if itemsRaw, exists := argvMap["items"]; exists {
			if itemsSlice, ok := itemsRaw.([]interface{}); ok {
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

// EmitAssumptionsTool implements assumption tracking
type EmitAssumptionsTool struct{}

func (t *EmitAssumptionsTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("EMIT_ASSUMPTIONS", "Declare assumptions and risks.",
		map[string]*schema.ParameterInfo{
			"items": &schema.ParameterInfo{
				Type: schema.Array, Required: true,
				ElemInfo: obj("Assumption item", true, map[string]*schema.ParameterInfo{
					"assumption": str("Assumption text", true),
					"risk":       str("Risk if false", true),
				}),
			},
		},
		map[string]any{"auditable": true},
	)
}

func (t *EmitAssumptionsTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	itemsRaw, ok := args["items"]
	if !ok {
		return &ToolResult{Error: fmt.Errorf("items parameter is required")}
	}

	var result strings.Builder
	result.WriteString("Assumptions declared:\n")

	if itemsSlice, ok := itemsRaw.([]interface{}); ok {
		for i, item := range itemsSlice {
			if itemMap, ok := item.(map[string]interface{}); ok {
				assumption := ""
				risk := ""
				if a, exists := itemMap["assumption"]; exists {
					if aStr, ok := a.(string); ok {
						assumption = aStr
					}
				}
				if r, exists := itemMap["risk"]; exists {
					if rStr, ok := r.(string); ok {
						risk = rStr
					}
				}

				result.WriteString(fmt.Sprintf("%d. Assumption: %s\n   Risk: %s\n", i+1, assumption, risk))
			}
		}
	}

	return &ToolResult{Content: result.String(), IsTerminating: false}
}

// EmitTodoListTool implements todo list management
type EmitTodoListTool struct{}

func (t *EmitTodoListTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("EMIT_TODO_LIST", "Sequenced plan with acceptance criteria.",
		map[string]*schema.ParameterInfo{
			"items": &schema.ParameterInfo{
				Type: schema.Array, Required: true,
				ElemInfo: obj("Todo item", true, map[string]*schema.ParameterInfo{
					"id":         str("Stable id", true),
					"title":      str("Short action", true),
					"rationale":  str("Why this matters", true),
					"acceptance": str("Definition of done", true),
					"files":      strArray("Files likely touched", false),
					"blockers":   strArray("Known blockers", false),
				}),
			},
			"depends_on": &schema.ParameterInfo{
				Type: schema.Array, Required: false,
				ElemInfo: &schema.ParameterInfo{
					Type: schema.Array, ElemInfo: str("Edge [from,to]", true),
				},
			},
		},
		map[string]any{"auditable": true, "requiresUserAck": true},
	)
}

func (t *EmitTodoListTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	itemsRaw, ok := args["items"]
	if !ok {
		return &ToolResult{Error: fmt.Errorf("items parameter is required")}
	}

	var result strings.Builder
	result.WriteString("Todo list created:\n")

	if itemsSlice, ok := itemsRaw.([]interface{}); ok {
		for _, item := range itemsSlice {
			if itemMap, ok := item.(map[string]interface{}); ok {
				id := getString(itemMap, "id")
				title := getString(itemMap, "title")
				rationale := getString(itemMap, "rationale")
				acceptance := getString(itemMap, "acceptance")

				result.WriteString(fmt.Sprintf("- [%s] %s\n  Rationale: %s\n  Done when: %s\n", 
					id, title, rationale, acceptance))
			}
		}
	}

	return &ToolResult{Content: result.String(), IsTerminating: true}
}

// ApplyPatchTool implements patch application
type ApplyPatchTool struct{}

func (t *ApplyPatchTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("APPLY_PATCH", "Apply unified diff; prefer dry_run first.",
		map[string]*schema.ParameterInfo{
			"patch":   str("Unified diff", true),
			"dry_run": boolean("Preview without writing", false),
			"intent":  str("Human-oriented purpose", false),
		},
		map[string]any{"sideEffects": "fs", "requires": "branch", "max_patch_bytes": 200000},
	)
}

func (t *ApplyPatchTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	patch, ok := args["patch"].(string)
	if !ok {
		return &ToolResult{Error: fmt.Errorf("patch parameter must be a string")}
	}

	dryRun := false
	if dr, exists := args["dry_run"]; exists {
		if drb, ok := dr.(bool); ok {
			dryRun = drb
		}
	}

	intent := ""
	if i, exists := args["intent"]; exists {
		if iStr, ok := i.(string); ok {
			intent = iStr
		}
	}

	result := "Applying patch"
	if dryRun {
		result = "Dry run: previewing patch"
	}
	if intent != "" {
		result += fmt.Sprintf(" (%s)", intent)
	}
	result += fmt.Sprintf("\nPatch size: %d bytes", len(patch))

	return &ToolResult{Content: result, IsTerminating: false}
}

// WriteFileTool implements file writing
type WriteFileTool struct{}

func (t *WriteFileTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("WRITE_FILE", "Write or create a file.",
		map[string]*schema.ParameterInfo{
			"path":        str("Destination path", true),
			"content":     str("File content", true),
			"create_dirs": boolean("Create parent dirs", false),
		},
		map[string]any{"sideEffects": "fs", "requires": "branch"},
	)
}

func (t *WriteFileTool) Run(ctx context.Context, args map[string]any) *ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		return &ToolResult{Error: fmt.Errorf("path parameter must be a string")}
	}

	content, ok := args["content"].(string)
	if !ok {
		return &ToolResult{Error: fmt.Errorf("content parameter must be a string")}
	}

	createDirs := false
	if cd, exists := args["create_dirs"]; exists {
		if cdb, ok := cd.(bool); ok {
			createDirs = cdb
		}
	}

	result := fmt.Sprintf("Writing file %s (%d bytes)", path, len(content))
	if createDirs {
		result += " with directory creation"
	}

	return &ToolResult{Content: result, IsTerminating: false}
}

// Helper function to safely extract string from map
func getString(m map[string]interface{}, key string) string {
	if val, exists := m[key]; exists {
		if str, ok := val.(string); ok {
			return str
		}
	}
	return ""
}