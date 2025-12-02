package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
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
Ask the smallest set of targeted questions to unblock progress on the current task.

Behavior:
- Prompts the user with one or more specific, concrete questions.
- Optionally explains why the information is needed so the user can answer efficiently.
- Ends the current reasoning pass and waits for the user's response; use as the last action in a turn.

Use When:
- You are blocked or uncertain and a small amount of user-provided context or preference would clearly unblock the next step.
- A decision is product-facing, subjective, or risky to guess (for example, UX tradeoffs, API shape preferences, or irreversible changes).

Avoid When:
- You can reasonably proceed by inspecting the codebase or using other tools (READ_FILE, FIND_FILES, GREP_REPO, etc.) instead of asking the user.
- You are merely curious or could answer by making safe, reversible assumptions documented in your response.
`,
			map[string]*schema.ParameterInfo{
				"questions": strArray("Array of specific, concise questions to ask the user; keep this list minimal (<=5) and avoid combining unrelated topics in a single question.", true),
				"why":       str("Optional brief explanation of why these questions are needed and how the answers will affect the plan.", false),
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

func (t *RequestUserInputTool) Describe(args *Args) (*ToolDescription, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return nil, err
	}

	preview := ""
	if len(va.questions) > 0 {
		preview = strings.TrimSpace(va.questions[0])
	}

	return &ToolDescription{
		Title:   "Request user input",
		Kind:    types.ToolKindThink,
		Preview: preview, // intentionally allowing potential empty preview
	}, nil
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
