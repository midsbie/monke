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

	if itemsSlice, ok := itemsRaw.([]any); ok {
		for _, item := range itemsSlice {
			if itemMap, ok := item.(map[string]any); ok {
				id := maputil.StringOrEmpty(itemMap, "id")
				title := maputil.StringOrEmpty(itemMap, "title")
				rationale := maputil.StringOrEmpty(itemMap, "rationale")
				acceptance := maputil.StringOrEmpty(itemMap, "acceptance")

				result.WriteString(fmt.Sprintf("- [%s] %s\n  Rationale: %s\n  Done when: %s\n",
					id, title, rationale, acceptance))
			}
		}
	}

	return &ToolResult{Content: result.String(), IsTerminating: true}
}
