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
					"description": str("Actionable description of the task", true),
					"acceptance":  str("Clear definition of what constitutes completion", true),
				}),
			},
		},
		map[string]any{
			"use_when":   []string{"context is sufficient to propose concrete steps and affected files are known"},
			"avoid_when": []string{"still exploring or blocked", "use EMIT_ASSUMPTIONS/REQUEST_USER_INPUT first"},
		},
	)
}

func (t *EmitTodoListTool) IsInternal() bool  { return true }
func (t *EmitTodoListTool) HumanName() string { return "Emit todo list" }

func (t *EmitTodoListTool) Preview(ctx context.Context, args *Args) (string, error) {
	return "", nil
}

func (t *EmitTodoListTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	var result strings.Builder
	result.WriteString("Todo list created:\n")

	for _, item := range va.items {
		result.WriteString(fmt.Sprintf("- %s\n  Done when: %s\n",
			item.description, item.acceptance))
	}

	return &ToolResult{Content: result.String(), IsTerminating: true}
}

type todoItem struct {
	description string
	acceptance  string
}

type emitTodoListArgs struct {
	items []todoItem
}

func (t *EmitTodoListTool) validateAndNormalizeArgs(args *Args) (*emitTodoListArgs, error) {
	items := args.ObjectSlice("items")
	if len(items) == 0 {
		return nil, fmt.Errorf("items parameter is required")
	}

	var todoItems []todoItem
	for _, item := range items {
		description := maputil.StringOrEmpty(item, "description")
		acceptance := maputil.StringOrEmpty(item, "acceptance")

		todoItems = append(todoItems, todoItem{
			description: description,
			acceptance:  acceptance,
		})
	}

	return &emitTodoListArgs{
		items: todoItems,
	}, nil
}
