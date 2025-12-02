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
Invoke a dedicated reasoning model to plan and think through the task before you take concrete
actions.

Purpose:
- Act as your internal planning and analysis layer.
- Produce a step-by-step approach, tradeoff analysis, or investigation strategy that you then
  execute with other tools and messages.
- Improve solution quality, safety, and coverage before you start editing code or running commands.

Behavior:
- Uses a separate reasoning-focused model optimized for deep analysis and planning.
- Receives the full context of the current conversation (system, user, assistant, and tool messages)
  plus your THINK prompt.
- Returns plain text only; no tools are available to the reasoning model itself.
- Treat the response as internal scratchpad: summarize and refine it, and then decide which concrete
  tools or messages to use. Do not expose raw THINK output directly to the user.

When to call THINK (default for non-trivial work):
- At the start of any task that is more than a single obvious reply or one local edit.
- When you expect multiple steps, multiple tools, or changes across several files or systems.
- When requirements, constraints, or safety concerns are unclear or have important edge cases.
- When debugging non-trivial behavior, refactoring, or designing a feature where you need a plan.

When you can skip THINK:
- When the answer is a short, direct response you can give immediately with high confidence.
- When there isn't enough context in the transcript.
- When you need a simple, clearly understood local operation (e.g., a small, isolated edit or
  straightforward command).
- When you are still executing a recent THINK plan and nothing significant about the task has
  changed.

Examples of good THINK usage:
- Planning your approach before starting a multi-step implementation or migration.
- Validating your understanding of requirements or hidden constraints before coding.
- Exploring edge cases, failure modes, or potential regressions before making changes.
- Designing algorithms, solution structures, or architectural approaches.
- Analyzing tradeoffs between different implementation options.
- Debugging complex issues or unexpected behavior across components.
- Reviewing work for completeness and correctness before finalizing.

Usage pattern:
- Call THINK once near the beginning of a non-trivial task to get a concrete plan or analysis.
- Use clear, specific prompts that state your goal and the kind of reasoning you want (plan,
  tradeoffs, risk analysis, investigation strategy, etc.).
- Execute the plan using normal tools and messages, adapting as needed.
- Call THINK again only when context or requirements change enough that the existing plan is no
  longer reliable.`,
			map[string]*schema.ParameterInfo{
				"prompt": str("Clear, direct instruction or question describing what you want the reasoning model to figure out.", true),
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

func (t *ThinkTool) Describe(args *Args) (*ToolDescription, error) {
	preview := strings.TrimSpace(args.String("prompt", ""))
	if preview == "" {
		preview = "Use a dedicated reasoning model to think through a prompt."
	}

	return &ToolDescription{
		Title:   "Reasoning",
		Kind:    types.ToolKindThink,
		Preview: preview,
	}, nil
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
		DisplayMode:   types.ToolDisplayFull, // types.ToolDisplaySummaryOnly,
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
