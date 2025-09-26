package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/maputil"
)

var (
	allowedTodoStatuses = map[string]struct{}{
		"pending": {},
		"ongoing": {},
		"done":    {},
	}
	markerTodoStatuses = map[string]string{
		"pending": "[ ]",
		"ongoing": "[o]",
		"done":    "[x]",
	}
)

var _ ToolProvider = (*UpdateTodoTool)(nil)

// UpdateTodoTool implements todo list management
type UpdateTodoTool struct{}

func (t *UpdateTodoTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("UPDATE_TODO", `Declare or update a sequenced plan of execution.

Behavior:
- when first declaring a plan of execution, always select a task as ongoing.

Use this tool when:
- context is sufficient to propose concrete steps.
- affected files are known.

Do not use this when:
- still exploring or blocked.
- tasks are simple and can be completed in less than 2 steps.`,
		map[string]*schema.ParameterInfo{
			"items": &schema.ParameterInfo{
				Type: schema.Array, Required: true,
				ElemInfo: obj("The complete list of TODO items that replaces the existing list", true, map[string]*schema.ParameterInfo{
					"description": str("Actionable description of the task", true),
					"status": &schema.ParameterInfo{
						Type:     schema.String,
						Desc:     "The status of the task",
						Required: true,
						Enum:     []string{"pending", "ongoing", "done"},
					},
				}),
			},
		},
		nil,
	)
}

func (t *UpdateTodoTool) IsInternal() bool  { return true }
func (t *UpdateTodoTool) HumanName() string { return "Update TODO" }

func (t *UpdateTodoTool) Preview(ctx context.Context, args *Args) (string, error) {
	return "", nil
}

func (t *UpdateTodoTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	var b strings.Builder
	b.WriteString("Todo list updated:\n")

	for _, item := range va.items {
		marker := markerTodoStatuses[item.status]
		if marker == "" {
			marker = "[" + item.status + "]"
		}

		b.WriteString(fmt.Sprintf("- %s %s\n", marker, item.description))
	}

	return &ToolResult{Content: b.String(), IsTerminating: false}
}

type todoItem struct {
	description string
	status      string
}

type updateTodoArgs struct {
	items []todoItem
}

func (t *UpdateTodoTool) validateAndNormalizeArgs(args *Args) (*updateTodoArgs, error) {
	items := args.ObjectSlice("items")
	if len(items) == 0 {
		return nil, fmt.Errorf("items parameter is required")
	}

	todoItems := make([]todoItem, 0, len(items))
	for i, item := range items {
		description := strings.TrimSpace(maputil.StringOrEmpty(item, "description"))
		if description == "" {
			return nil, fmt.Errorf("items[%d].description is required", i)
		}

		status := strings.ToLower(strings.TrimSpace(maputil.StringOrEmpty(item, "status")))
		if _, ok := allowedTodoStatuses[status]; !ok {
			return nil, fmt.Errorf("items[%d].status must be one of: pending | ongoing | done", i)
		}

		todoItems = append(todoItems, todoItem{
			description: description,
			status:      status,
		})
	}

	return &updateTodoArgs{items: todoItems}, nil
}
