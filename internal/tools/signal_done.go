package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

var _ ToolProvider = (*SignalDoneTool)(nil)

// SignalDoneTool implements reasoning termination functionality
type SignalDoneTool struct{}

// ToolInfo returns the schema information for the SIGNAL_DONE tool
func (t *SignalDoneTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("SIGNAL_DONE", `
Declare completion and summarize what was produced/changed.

Use this tool when work for the current request is complete and audited.

Avoid this tool if:
- outstanding steps/tests remain; prefer PLANNER tool if follow-ups exist.
`,
		map[string]*schema.ParameterInfo{
			"summary": str("Summary of what was accomplished and any artifacts created", true),
		},
		nil,
	)
}

func (t *SignalDoneTool) IsInternal() bool  { return true }
func (t *SignalDoneTool) IsSafe() bool      { return true }
func (t *SignalDoneTool) HumanName() string { return "Signal done" }

func (t *SignalDoneTool) Preview(ctx context.Context, args *Args) (string, error) {
	return "", nil
}

// Run executes the done signaling operation
func (t *SignalDoneTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	result := fmt.Sprintf("Task completed: %s", va.summary)

	return ToolSuccess{
		Content:       result,
		IsTerminating: true, // This tool terminates reasoning
	}
}

type signalDoneArgs struct {
	summary string
}

func (t *SignalDoneTool) validateAndNormalizeArgs(args *Args) (*signalDoneArgs, error) {
	summary, err := args.RequiredString("summary")
	if err != nil {
		return nil, err
	}

	return &signalDoneArgs{
		summary: summary,
	}, nil
}
