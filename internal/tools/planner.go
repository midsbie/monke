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

var _ ToolProvider = (*PlannerTool)(nil)

// PlannerTool implements todo list management
type PlannerTool struct {
	toolInfo *schema.ToolInfo
}

// NewPlannerTool creates a new PlannerTool with cached schema
func NewPlannerTool() *PlannerTool {
	return &PlannerTool{
		toolInfo: makeToolInfo("PLANNER", `Declare or update a sequenced plan of execution.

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
		),
	}
}

func (t *PlannerTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *PlannerTool) Name() string               { return t.toolInfo.Name }
func (t *PlannerTool) HumanName() string          { return "Planner" }
func (t *PlannerTool) IsInternal() bool           { return true }
func (t *PlannerTool) IsSafe() bool               { return true }

func (t *PlannerTool) Preview(ctx context.Context, args *Args) (string, error) {
	return "", nil
}

func (t *PlannerTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	var b strings.Builder
	b.WriteString("TODO:\n")

	for _, item := range va.items {
		marker := markerTodoStatuses[item.status]
		if marker == "" {
			marker = "[" + item.status + "]"
		}

		b.WriteString(fmt.Sprintf("- %s %s\n", marker, item.description))
	}

	summary := fmt.Sprintf("Updated TODO list (%d items)", len(va.items))

	return ToolSuccess{
		Content:       b.String(),
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"items": len(va.items)},
	}
}

type todoItem struct {
	description string
	status      string
}

type plannerArgs struct {
	items []todoItem
}

func (t *PlannerTool) validateAndNormalizeArgs(args *Args) (*plannerArgs, error) {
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

	return &plannerArgs{items: todoItems}, nil
}
