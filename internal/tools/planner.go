package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/maputil"
	"github.com/midsbie/monke/internal/types"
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

var _ Provider = (*PlannerTool)(nil)

// PlannerTool implements todo list management
type PlannerTool struct {
	toolInfo *schema.ToolInfo
}

// NewPlannerTool creates a new PlannerTool with cached schema
func NewPlannerTool() *PlannerTool {
	return &PlannerTool{
		toolInfo: makeToolInfo("PLANNER", `
Declare or update a sequenced plan of execution for the current task.

Behavior:
- Treat each call as the complete, ordered TODO list that replaces any existing plan.
- Use "pending" for steps not yet started, "ongoing" for the single step currently in progress, and "done" for completed steps.
- When first declaring a plan, always select exactly one task as ongoing (unless everything is already done).
- Keep the plan small and focused (for example, 3–7 steps) and update it only at meaningful checkpoints.

Use When:
- The task is non-trivial and requires multiple actions.
- The work has logical phases or dependencies.
- Task ambiguity is mitigated by outlining goals.
- Context is sufficient to propose concrete, verifiable steps.
- The user asks for a plan or provides a multi-part prompt.

Avoid When:
- You are still exploring, gathering context, or blocked on unknowns.
- The task is simple enough to complete in one or two quick actions without a plan.`,
			map[string]*schema.ParameterInfo{
				"items": {
					Type: schema.Array, Required: true,
					ElemInfo: obj("The complete, ordered list of TODO items that replaces the existing plan for this task.", true, map[string]*schema.ParameterInfo{
						"description": str("Short, actionable description of the step; the order of items represents execution order.", true),
						"status": {
							Type:     schema.String,
							Desc:     "Status of this step: \"pending\" (not started), \"ongoing\" (currently being worked on), or \"done\" (completed). There should be at most one \"ongoing\" step at a time.",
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

func (t *PlannerTool) Describe(args *Args) (*ToolDescription, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return nil, err
	}

	title := fmt.Sprintf("Update TODO plan (%d items)", len(va.items))
	preview := "Declare or update the TODO plan for this task."

	return &ToolDescription{
		Title:   title,
		Kind:    types.ToolKindThink,
		Preview: preview,
	}, nil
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
