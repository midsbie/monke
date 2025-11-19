package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
)

var _ Provider = (*ThinkTool)(nil)

// ThinkTool delegates reasoning to a dedicated model without tool calls.
type ThinkTool struct {
	toolInfo *schema.ToolInfo
	model    modelclient.ModelClient
}

// NewThinkTool creates a new ThinkTool with cached schema.
func NewThinkTool(model modelclient.ModelClient) *ThinkTool {
	return &ThinkTool{
		model: model,
		toolInfo: makeToolInfo("THINK", `
Invoke a dedicated reasoning model to deeply think through a question, plan, or problem.

Behavior:
- Sends the provided prompt (and optional context) to the configured reasoning model.
- Tool calls are disabled for this sub-invocation; the reasoning model only produces text.
- Returns the reasoning model's response as plain text.

Use When:
- You need a detailed plan, multi-step approach, or deep analysis.
- The main model would benefit from slower, more deliberate reasoning.

Avoid When:
- A quick, direct answer is sufficient without extra reasoning.`,
			map[string]*schema.ParameterInfo{
				"prompt": str("The primary reasoning task or question to think through.", true),
			},
			nil,
		),
	}
}

func (t *ThinkTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *ThinkTool) Name() string               { return t.toolInfo.Name }
func (t *ThinkTool) HumanName() string          { return "Think" }
func (t *ThinkTool) IsInternal() bool           { return true }
func (t *ThinkTool) IsSafe() bool               { return true }

func (t *ThinkTool) PermissionText(args *Args) (string, error) {
	prompt := strings.TrimSpace(args.String("prompt", ""))
	if prompt == "" {
		return "Use a dedicated reasoning model (tools disabled) to think through the prompt.", nil
	}

	return fmt.Sprintf(
		"Use a dedicated reasoning model to think through:\n\n%s",
		prompt), nil
}

func (t *ThinkTool) Run(ctx context.Context, args *Args) ToolResult {
	if t.model == nil {
		return ToolFailure{Err: fmt.Errorf("reasoning model client not configured")}
	}

	prompt, err := args.RequiredString("prompt")
	if err != nil {
		return ToolFailure{Err: err}
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return ToolFailure{Err: fmt.Errorf("prompt parameter is required")}
	}

	userMsg := schema.UserMessage(prompt)
	resp, usage, err := t.model.Generate(ctx, []*schema.Message{userMsg}, nil)
	if err != nil {
		return ToolFailure{
			Err:     fmt.Errorf("reasoning model call failed: %w", err),
			Summary: "Reasoning model call failed",
		}
	}

	text := strings.TrimSpace(modelclient.TextFromMessage(resp))
	return ToolSuccess{
		Content:       text,
		IsTerminating: false,
		Summary:       "Generated reasoning model response",
		Usage:         &usage,
	}
}
