package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/types"
)

var (
	_ Provider           = (*ThinkTool)(nil)
	_ ContextualProvider = (*ThinkTool)(nil)
)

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
Invoke a dedicated high-capability reasoning model to perform careful thinking before you continue
acting.

Behavior:
- Uses a separate reasoning-focused model that may be slower and more expensive but better at deep
  analysis and long-horizon planning.
- Receives the full context of the current turn from the agent (system, user, assistant, and tool
  messages) and sends it, together with your prompt, to the reasoning model.
- Returns only plain text; no tools are available to the reasoning model itself.
- You should treat the response as your own internal scratchpad: summarize, refine, and then decide
  which concrete tools or messages to use next.

Use When:
- The task requires multi-step planning, architecture or API design, or understanding a
  large/unfamiliar codebase.
- You feel uncertain about the safest or most robust approach, or need to compare several options
  before acting.
- You need to design an algorithm, migration, or refactor, or to deeply analyze a bug, performance
  issue, or complex diff.

Avoid When:
- The answer is straightforward, local, or already clear from existing context.
- You only need to read/edit files, search, or run a concrete command; use the specialized
  filesystem/search/command tools instead.

Guidelines:
- Prefer calling THINK once near the start of a complex task to produce a concrete, step-by-step
  plan, and again only if requirements or context change significantly.
- In "prompt", clearly state the goal, constraints, and the exact kind of output you want (plan,
  tradeoff analysis, risk assessment, etc.).`,
			map[string]*schema.ParameterInfo{
				"prompt": str("Clear, direct instruction or question describing what you want the reasoning model to figure out (for example: plan, design, investigation strategy, or tradeoff analysis).", true),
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
		return "Use a dedicated reasoning model to think through a prompt.", nil
	}

	return fmt.Sprintf(
		"Use a dedicated reasoning model to think through:\n\n%s",
		prompt), nil
}

func (t *ThinkTool) Run(ctx context.Context, args *Args) ToolResult {
	return t.RunWithContext(ctx, args, nil)
}

func (t *ThinkTool) RunWithContext(ctx context.Context, args *Args, execCtx *ExecutionContext) ToolResult {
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

	// Build message context making sure to append a final user message containing the THINK
	// prompt so the reasoning model knows what to focus on, then run the prompt.
	msgs := t.buildContextMessages(execCtx)
	msgs = append(msgs, schema.UserMessage(prompt))
	resp, usage, err := t.model.Generate(ctx, msgs, nil)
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
		Format:        types.ContentFormatMarkdown,
	}
}

// buildContextMessages builds a sanitized, tool-free view of the conversation context for the
// reasoning model. It removes tool role messages and tool-calling metadata, preserving only textual
// content, to prevent failures with models that don't support tool calls.
func (*ThinkTool) buildContextMessages(execCtx *ExecutionContext) []*schema.Message {
	msgs := make([]*schema.Message, 0, 1)
	if execCtx != nil && len(execCtx.Messages) > 0 {
		for _, m := range execCtx.Messages {
			if m == nil {
				continue
			}

			text := strings.TrimSpace(modelclient.TextFromMessage(m))
			if text == "" {
				continue
			}

			switch m.Role {
			case schema.System:
				msgs = append(msgs, schema.SystemMessage(text))
			case schema.User:
				msgs = append(msgs, schema.UserMessage(text))
			case schema.Assistant:
				msgs = append(msgs, schema.AssistantMessage(text, nil))
			case schema.Tool:
				// Treat tool results as user-provided context for the reasoning
				// model. The tool name and call ID are intentionally omitted to
				// avoid leaking tool-calling metadata.
				msgs = append(msgs, schema.UserMessage(text))
			default:
				// Conservatively treat unknown roles as user context.
				msgs = append(msgs, schema.UserMessage(text))
			}
		}
	}
	return msgs
}
