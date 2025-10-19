package agent

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/utf8util"
)

type turnRound struct {
	runner *turnRunner
	closed bool
	log    *slog.Logger
}

func newTurnRound(runner *turnRunner, blog *slog.Logger, round int) turnRound {
	log := blog.With("round", round)
	log.Info("round.begin")
	return turnRound{
		runner: runner,
		log:    log,
	}
}

func (r *turnRound) fail(err error) {
	r.runner.err = err
	r.runner.stopReason = types.StopReasonError
	r.close()
}

func (r *turnRound) cancel() {
	r.runner.stopReason = types.StopReasonCancelled
	r.close()
}

func (r *turnRound) end() {
	r.runner.stopReason = types.StopReasonEndTurn
	r.close()
}

func (r *turnRound) close() {
	if !r.closed {
		r.log.Info("round.end")
		r.closed = true
	}
}

// turnRunner encapsulates a single turn's lifecycle and event emission.
type turnRunner struct {
	a    *Agent
	ctx  context.Context
	ch   chan<- events.Event
	auth Authorizer

	usage      types.TokenUsage
	err        error
	stopReason types.StopReason
}

func newTurnRunner(a *Agent, ctx context.Context, ch chan<- events.Event, auth Authorizer) *turnRunner {
	return &turnRunner{
		a:          a,
		ctx:        ctx,
		ch:         ch,
		auth:       auth,
		stopReason: types.StopReasonUnknown,
	}
}

func (t *turnRunner) run() (*Response, error) {
	bl := logging.Sub("agent.turn")

	_ = sendEvent(t.ctx, t.ch, events.NewTurnBegin())
	bl.Info("turn.begin")

	for round := 1; t.stopReason == types.StopReasonUnknown && round <= t.a.maxRounds; round++ {
		r := newTurnRound(t, bl, round)

		// Assemble context (includes validation/repair)
		r.log.Debug("context.assemble.start")
		msgs, err := t.a.assembleContext()
		if err != nil {
			r.log.Error("context.assemble.error", "error", err)
			r.fail(err)
			break
		}

		r.log.Debug("context.assemble.ok")

		dumpMessages(r.log, round, msgs)

		// Model call with timeout
		roundCtx, roundCancel := context.WithTimeout(t.ctx, t.a.timeout)
		r.log.Info("model.generate.start",
			"messages.count", len(msgs),
			"tools.available", len(t.a.toolRegistry.ToolInfos()))
		resp, usage, err := t.a.modelClient.Generate(roundCtx, msgs, t.a.toolRegistry.ToolInfos())
		roundCancel()
		if err != nil {
			r.log.Error("model.generate.error", "error", err)
			agentErr := &AgentError{
				Code:    "model_generation_failed",
				Message: "The model failed to generate a response. Please check your model configuration and API key.",
				Cause:   err,
			}
			r.fail(agentErr)
			break
		}

		// Update cumulative usage
		t.usage.Input += usage.Input
		t.usage.Cached += usage.Cached
		t.usage.Output += usage.Output

		r.log.Info("model.generate.end",
			"tokens.input", usage.Input,
			"tokens.cached", usage.Cached,
			"tokens.output", usage.Output,
			"content.chars", len(resp.Content),
			"tool.calls", len(resp.ToolCalls),
			"content.preview", utf8util.Ellipsis(resp.Content, 50))

		// Emit assistant output with usage bundled in the same event
		text := modelclient.TextFromMessage(resp)
		if !sendEvent(t.ctx, t.ch, events.NewAssistantChunk(text, &t.usage)) {
			r.log.Info("event.emit.cancelled")
			r.cancel()
			break
		}
		r.log.Debug("assistant.chunk.emit")

		// Append assistant message to transcript
		assistantMsg := &chat.Message{
			ID:   chat.GenerateTurnID(),
			Data: resp,
			Meta: chat.Meta{CreatedAt: time.Now(), Usage: &usage},
		}
		if appendErr := t.a.store.Append(assistantMsg); appendErr != nil {
			r.log.Error("transcript.append.error", "error", appendErr)
			r.cancel()
			break
		}
		r.log.Debug("transcript.append.ok")

		// If there are no tool calls, end the turn.
		if !hasToolCalls(resp) {
			r.log.Info("tool.calls.none")
			r.end()
			break
		}

		// Execute tool calls with authorization
		r.log.Info("tool.calls.process", "tool.calls", len(resp.ToolCalls))
		endTurn := t.executeToolCalls(round, resp.ToolCalls)
		if endTurn {
			r.end()
			break
		}

		r.close()
	}

	// Max rounds reached is assumed if stop reason is still unknown at this point
	if t.stopReason == types.StopReasonUnknown {
		bl.Info("turn.max_rounds.reached")
		t.stopReason = types.StopReasonMaxTurnExceeded
	}

	_ = sendEvent(t.ctx, t.ch, events.NewTurnEnd(t.stopReason))
	bl.Info("turn.end",
		"stop.reason", t.stopReason.String(),
		"tokens.input", t.usage.Input,
		"tokens.cached", t.usage.Cached,
		"tokens.output", t.usage.Output)

	return &Response{StopReason: t.stopReason, Usage: t.usage}, t.err
}

// executeToolCalls processes tool calls with authorization from the client
// Returns whether the reasoning chain should terminate
func (t *turnRunner) executeToolCalls(round int, toolCalls []schema.ToolCall) bool {
	base := logging.Sub("agent.tool_call", slog.Int("round", round))
	base.Debug("tool.calls.process", "tool.calls", len(toolCalls))

	shouldTerminate := false
	for i, toolCall := range toolCalls {
		callLogger := toolCallLogger(base, round, i, toolCall)

		tp, args, err := t.a.toolRegistry.PrepareToolCall(toolCall)
		if err != nil {
			logToolCall(callLogger, &toolCall, err, "tool.prep.error")

			schemaMsg := t.a.appendToolError(toolCall, "prep_error", err.Error())
			if !sendEvent(t.ctx, t.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		// Request authorization using the Authorizer interface
		preview, err := tp.Preview(t.ctx, args)
		if err != nil {
			logToolCall(callLogger, &toolCall, err, "tool.preview.error")
			preview = fmt.Sprintf("Preview unavailable: %v", err)
		} else {
			// Preparation succeeded; log args and preview at Debug level
			logToolCall(callLogger, &toolCall, "tool.prep.ok")
			callLogger.Debug("tool.preview.ok",
				"preview.len", len(preview),
				"preview.preview", redact(preview, 160))
		}

		authResult, err := t.auth.Authorize(t.ctx, tp, preview, toolCall.ID)
		if err != nil {
			logToolCall(callLogger, &toolCall, err, "tool.auth.error")

			schemaMsg := t.a.appendToolError(toolCall, "auth_error", err.Error())
			if !sendEvent(t.ctx, t.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		switch authResult.Status {
		case ToolAuthApproved:
			if !sendEvent(t.ctx, t.ch, events.NewToolCallStart(toolCall.ID, toolCall.Function.Name, preview)) {
				return true
			}

			// Execute the authorized tool
			callLogger.Info("tool.auth.approved",
				"auth.status", "approved")

			callLogger.Info("tool.exec.start")

			var schemaMsg *schema.Message
			var summary string
			var metrics map[string]int
			var ok bool

			startTime := time.Now()
			result := t.a.toolRegistry.ExecuteToolCall(t.ctx, toolCall)
			duration := time.Since(startTime)

			switch rr := result.(type) {
			case tools.ToolSuccess:
				schemaMsg = t.a.appendToolMsg(toolCall, rr.Content, rr.IsTerminating)
				summary = rr.Summary
				metrics = rr.Metrics
				ok = true
				attrs := []any{
					"duration", duration,
					"content.chars", len(rr.Content),
					"terminating", rr.IsTerminating,
				}
				attrs = enrichMetrics(attrs, metrics)
				callLogger.Info("tool.exec.end", attrs...)

				// Check if this tool result should terminate the reasoning chain
				if rr.IsTerminating {
					shouldTerminate = true
				}

			case tools.ToolFailure:
				content := fmt.Sprintf("Tool execution error:\n%s", rr.Err.Error())
				if rr.PartialContent != "" {
					content = fmt.Sprintf("Tool execution error:\n%s\n\nPartial output:\n%s", rr.Err.Error(), rr.PartialContent)
				}
				schemaMsg = t.a.appendToolMsg(toolCall, content, false)
				summary = rr.Summary
				callLogger.Error("tool.exec.end",
					"error", rr.Err,
					"duration", duration)
			}

			callLogger.Debug("tool.result.appended",
				"content.chars", len(schemaMsg.Content))

			if !sendEvent(t.ctx, t.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, duration, summary, metrics, ok)) {
				return true
			}

		case ToolAuthDeniedByUser:
			schemaMsg := t.a.appendToolError(toolCall, "denied_by_user", authResult.Reason)

			callLogger.Info("tool.auth.denied",
				"auth.status", "denied",
				"auth.reason", authResult.Reason)

			if !sendEvent(t.ctx, t.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

		case ToolAuthDeniedPrepError:
			schemaMsg := t.a.appendToolError(toolCall, "input_error", authResult.Reason)

			callLogger.Error("tool.auth.error",
				"error", authResult.Err,
				"auth.status", "error",
				"auth.reason", authResult.Reason)

			if !sendEvent(t.ctx, t.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

		default:
			schemaMsg := t.a.appendToolError(toolCall, "denied_unknown_status", "unknown tool authorization status")

			callLogger.Warn("tool.auth.unknown_status",
				"auth.status_code", int(authResult.Status))

			if !sendEvent(t.ctx, t.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}
		}
	}

	return shouldTerminate
}
