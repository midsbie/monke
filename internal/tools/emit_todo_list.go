package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/maputil"
)

var _ ToolProvider = (*EmitTodoListTool)(nil)

// EmitTodoListTool implements todo list management
type EmitTodoListTool struct{}

func (t *EmitTodoListTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("EMIT_TODO_LIST", "Declare a sequenced plan with acceptance criteria for human acknowledgment.",
		map[string]*schema.ParameterInfo{
			"items": &schema.ParameterInfo{
				Type: schema.Array, Required: true,
				ElemInfo: obj("Todo item with ID, title, rationale and and acceptance criteria", true, map[string]*schema.ParameterInfo{
					"id":         str("Stable unique identifier for the task", true),
					"title":      str("Short actionable description of the task", true),
					"acceptance": str("Clear definition of what constitutes completion", true),
					"rationale":  str("Concise explanation of why this task is important", true),
				}),
			},
		},
		map[string]any{
			"use_when":   []string{"context is sufficient to propose concrete steps and affected files are known"},
			"avoid_when": []string{"still exploring or blocked", "use EMIT_ASSUMPTIONS/REQUEST_USER_INPUT first"},
		},
	)
}

func (t *EmitTodoListTool) Run(ctx context.Context, args *Args) *ToolResult {
	items := args.ObjectSlice("items")
	if len(items) == 0 {
		return &ToolResult{Error: fmt.Errorf("items parameter is required")}
	}

	var result strings.Builder
	result.WriteString("Todo list created:\n")

	for _, item := range items {
		id := maputil.StringOrEmpty(item, "id")
		title := maputil.StringOrEmpty(item, "title")
		rationale := maputil.StringOrEmpty(item, "rationale")
		acceptance := maputil.StringOrEmpty(item, "acceptance")

		result.WriteString(fmt.Sprintf("- [%s] %s\n  Rationale: %s\n  Done when: %s\n",
			id, title, rationale, acceptance))
	}

	return &ToolResult{Content: result.String(), IsTerminating: true}
}
