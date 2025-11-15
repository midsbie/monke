package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

var _ Provider = (*RequestUserInputTool)(nil)

// RequestUserInputTool implements user interaction functionality
type RequestUserInputTool struct {
	toolInfo *schema.ToolInfo
}

// NewRequestUserInputTool creates a new RequestUserInputTool with cached schema
func NewRequestUserInputTool() *RequestUserInputTool {
	return &RequestUserInputTool{
		toolInfo: makeToolInfo("REQUEST_USER_INPUT", `
Ask the smallest set of targeted questions to unblock progress.

Behavior:
- Prompts the user with specific questions.
- Provides rationale for the questions if needed.

Use When:
- A clarification provided by the user is needed to proceed.
- A decision is product-facing or exploration cannot proceed safely.

Avoid When:
- Can proceed by inspecting the codebase/tools without user input.
`,
			map[string]*schema.ParameterInfo{
				"questions": strArray("Array of specific questions to ask the user", true),
				"why":       str("Brief explanation of why these questions are needed", false),
			},
			nil,
		),
	}
}

func (t *RequestUserInputTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *RequestUserInputTool) Name() string               { return t.toolInfo.Name }
func (t *RequestUserInputTool) HumanName() string          { return "Request user input" }
func (t *RequestUserInputTool) IsInternal() bool           { return true }
func (t *RequestUserInputTool) IsSafe() bool               { return true }

func (t *RequestUserInputTool) PermissionText(args *Args) (string, error) {
	return "", nil
}

// Run executes the user input request operation
func (t *RequestUserInputTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	// Build the result content
	var result strings.Builder
	result.WriteString("User input requested:\n")

	for i, question := range va.questions {
		result.WriteString(fmt.Sprintf("%d. %s\n", i+1, question))
	}

	// Add rationale if provided
	if va.why != "" {
		result.WriteString(fmt.Sprintf("\nRationale: %s", va.why))
	}

	summary := fmt.Sprintf("Requested user input (%d questions)", len(va.questions))

	return ToolSuccess{
		Content:       result.String(),
		IsTerminating: true, // User input requests terminate reasoning
		Summary:       summary,
		Metrics:       map[string]int{"questions": len(va.questions)},
	}
}

type requestUserInputArgs struct {
	questions []string
	why       string
}

func (t *RequestUserInputTool) validateAndNormalizeArgs(args *Args) (*requestUserInputArgs, error) {
	questions := args.StringSlice("questions", nil)
	if len(questions) == 0 {
		return nil, fmt.Errorf("questions parameter is required and must contain at least one question")
	}

	why := args.String("why", "")

	return &requestUserInputArgs{
		questions: questions,
		why:       why,
	}, nil
}
