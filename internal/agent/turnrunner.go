package agent

import (
	"context"
	"fmt"
	"io"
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
	pub  EventPublisher
	auth Authorizer

	usage      types.TokenUsage
	err        error
	stopReason types.StopReason
}

func newTurnRunner(a *Agent, ctx context.Context, pub EventPublisher, auth Authorizer) *turnRunner {
	return &turnRunner{
		a:          a,
		ctx:        ctx,
		pub:        pub,
		auth:       auth,
		stopReason: types.StopReasonUnknown,
	}
}

func (t *turnRunner) run() (*Response, error) {
	bl := logging.Sub("agent.turn")

	_ = sendEvent(t.ctx, t.pub, events.NewTurnBegin())
	bl.Info("turn.begin")

	for round := 1; t.stopReason == types.StopReasonUnknown && round <= t.a.maxRounds; round++ {
		r := newTurnRound(t, bl, round)

		r.log.Debug("context.assemble.begin")
		msgs, err := t.a.assembleContext()
		if err != nil {
			r.log.Error("context.assemble.error", "error", err)
			r.fail(err)
			break
		}

		r.log.Debug("context.assemble.end")
		dumpMessages(r.log, round, msgs)

		// Model streaming call with timeout
		roundCtx, roundCancel := context.WithTimeout(t.ctx, t.a.timeout)
		r.log.Info("model.stream.begin",
			"messages.count", len(msgs),
			"tools.available", len(t.a.toolRegistry.ToolInfos()))
		stream, err := t.a.modelClient.Stream(roundCtx, msgs, t.a.toolRegistry.ToolInfos())
		if err != nil {
			roundCancel()
			r.log.Error("model.stream.error", "error", err)
			agentErr := &AgentError{
				Code:    "model_generation_failed",
				Message: "The model failed to generate a response. Please check your model configuration and API key.",
				Cause:   err,
			}
			r.fail(agentErr)
			break
		}
		defer stream.Close()
		defer roundCancel()

		// Stream chunks and accumulate response
		var resp *schema.Message
		var usage types.TokenUsage
		var cumulative types.TokenUsage
		toolCallAcc := modelclient.NewToolCallAccumulator()
		throttler := NewChunkThrottler(t.pub, 10, &cumulative)

		for {
			chunk, recvErr := stream.Recv()
			if recvErr == io.EOF {
				break
			}
			if recvErr != nil {
				r.log.Error("model.stream.recv.error", "error", recvErr)
				agentErr := &AgentError{
					Code:    "model_stream_failed",
					Message: "The model stream encountered an error.",
					Cause:   recvErr,
				}
				r.fail(agentErr)
				break
			}

			// Accumulate text content
			if resp == nil {
				resp = chunk
			} else {
				resp.Content += chunk.Content
				if len(chunk.MultiContent) > 0 {
					resp.MultiContent = append(resp.MultiContent, chunk.MultiContent...)
				}
			}

			// Accumulate tool calls
			toolCallAcc.Accumulate(chunk.ToolCalls)

			// Extract usage from chunk (typically in last chunk, but update as we go)
			if chunk.ResponseMeta != nil {
				resp.ResponseMeta = chunk.ResponseMeta
				if chunk.ResponseMeta.Usage != nil {
					usage = types.TokenUsage{
						Input:  chunk.ResponseMeta.Usage.PromptTokens,
						Cached: chunk.ResponseMeta.Usage.PromptTokenDetails.CachedTokens,
						Output: chunk.ResponseMeta.Usage.CompletionTokens,
					}
				}
			}

			// Update cumulative usage for UI feedback
			cumulative = types.TokenUsage{
				Input:  t.usage.Input + usage.Input,
				Cached: t.usage.Cached + usage.Cached,
				Output: t.usage.Output + usage.Output,
			}

			// Emit chunk event with text delta (throttled)
			text := modelclient.TextFromMessage(chunk)
			if !throttler.Add(t.ctx, text) {
				r.log.Info("event.emit.cancelled")
				r.cancel()
				break
			}
		}

		// Flush any remaining buffered chunks
		if !throttler.Flush(t.ctx) {
			r.log.Info("event.emit.cancelled")
			r.cancel()
		}

		// Set accumulated tool calls on response
		resp.ToolCalls = toolCallAcc.ToArray()

		// Check if we should bail after stream processing
		if t.stopReason != types.StopReasonUnknown {
			break
		}

		// Handle empty stream
		if resp == nil {
			r.log.Warn("model.stream.empty: received no chunks from model")
			agentErr := &AgentError{
				Code:    "model_empty_stream",
				Message: "The model returned an empty response.",
				Cause:   nil,
			}
			r.fail(agentErr)
			break
		}

		// Update final cumulative usage
		t.usage.Input += usage.Input
		t.usage.Cached += usage.Cached
		t.usage.Output += usage.Output

		r.log.Info("model.stream.end",
			"tokens.input", usage.Input,
			"tokens.cached", usage.Cached,
			"tokens.output", usage.Output,
			"content.chars", len(resp.Content),
			"tool.calls", len(resp.ToolCalls),
			"content.preview", utf8util.Ellipsis(resp.Content, 50))

		// Append assistant message to transcript
		assistantEntry := &chat.Entry{
			ID:      chat.GenerateTurnID(),
			Message: resp,
			Meta:    chat.Meta{CreatedAt: time.Now(), Usage: &usage},
		}
		if appendErr := t.a.store.Append(assistantEntry); appendErr != nil {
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

	_ = sendEvent(t.ctx, t.pub, events.NewTurnEnd(t.stopReason))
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
	for i, tc := range toolCalls {
		callLogger := toolCallLogger(base, round, i, tc)

		call, err := t.a.toolRegistry.Bind(tc)
		if err != nil {
			logToolCall(callLogger, &tc, err, "tool.prep.error")

			entry := makeToolBindErrorEntry(tc, "prep_error", err.Error())
			t.a.appendEntry(entry)
			if !sendEvent(t.ctx, t.pub, failedBindToolResultEvent(tc, entry.Message, 0)) {
				return true
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		// Request authorization using the Authorizer interface
		permissionText, err := call.PermissionText()
		if err != nil {
			logToolCall(callLogger, &tc, err, "tool.permissionText.error")
			permissionText = fmt.Sprintf("Permission text unavailable: %v", err)
		}

		// Preparation succeeded; log args and permissionText at Debug level
		logToolCall(callLogger, &tc, "tool.prep.ok")
		callLogger.Debug("tool.permissionText.ok",
			"permissionText.len", len(permissionText),
			"permissionText.text", redact(permissionText, 160))

		authResult, err := t.auth.Authorize(t.ctx, call)
		if err != nil {
			logToolCall(callLogger, &tc, err, "tool.auth.error")

			entry := makeToolErrorEntry(call, "auth_error", err.Error())
			t.a.appendEntry(entry)
			if !sendEvent(t.ctx, t.pub, failedToolResultEvent(call, entry.Message, 0)) {
				return true
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		switch authResult.Status {
		case ToolAuthApproved:
			if !sendEvent(t.ctx, t.pub, toolStartEvent(call, permissionText)) {
				return true
			}

			// Execute the authorized tool
			callLogger.Info("tool.auth.approved", "auth.status", "approved")
			callLogger.Info("tool.exec.start")

			var entry *chat.Entry
			var ev events.ToolResultEvent
			startTime := time.Now()
			result := call.Execute(t.ctx)
			duration := time.Since(startTime)

			switch rr := result.(type) {
			case tools.ToolSuccess:
				entry = makeToolEntry(call, rr.Content, rr.IsTerminating)
				t.a.appendEntry(entry)
				attrs := []any{
					"duration", duration,
					"content.chars", len(rr.Content),
					"terminating", rr.IsTerminating,
				}
				ev = successToolResultEvent(call, entry.Message, duration, rr.Summary, rr.Metrics)
				callLogger.Info("tool.exec.end", enrichMetrics(attrs, rr.Metrics)...)

				// Check if this tool result should terminate the reasoning chain
				if rr.IsTerminating {
					shouldTerminate = true
				}

			case tools.ToolFailure:
				content := func() string {
					s := fmt.Sprintf("Tool execution error:\n%s", rr.Err.Error())
					if rr.PartialContent == "" {
						return s
					}

					return fmt.Sprintf("%s\n\nPartial output:\n%s", s, rr.PartialContent)
				}()
				entry = makeToolEntry(call, content, false)
				t.a.appendEntry(entry)
				ev = failedToolResultEvent(call, entry.Message, duration)
				callLogger.Error("tool.exec.end", "error", rr.Err, "duration", duration)
			}

			callLogger.Debug("tool.result.appended", "content.chars", len(entry.Message.Content))

			if !sendEvent(t.ctx, t.pub, ev) {
				return true
			}

		case ToolAuthDeniedByUser:
			callLogger.Info("tool.auth.denied", "auth.status", "denied", "auth.reason", authResult.Reason)

			entry := makeToolErrorEntry(call, "denied_by_user", authResult.Reason)
			t.a.appendEntry(entry)
			if !sendEvent(t.ctx, t.pub, failedToolResultEvent(call, entry.Message, 0)) {
				return true
			}

		case ToolAuthDeniedPrepError:
			callLogger.Error("tool.auth.error",
				"error", authResult.Err,
				"auth.status", "error",
				"auth.reason", authResult.Reason)

			entry := makeToolErrorEntry(call, "input_error", authResult.Reason)
			t.a.appendEntry(entry)
			if !sendEvent(t.ctx, t.pub, failedToolResultEvent(call, entry.Message, 0)) {
				return true
			}

		default:
			callLogger.Warn("tool.auth.unknown_status", "auth.status_code", int(authResult.Status))

			entry := makeToolErrorEntry(call, "denied_unknown_status", "unknown tool authorization status")
			t.a.appendEntry(entry)
			if !sendEvent(t.ctx, t.pub, failedToolResultEvent(call, entry.Message, 0)) {
				return true
			}
		}
	}

	return shouldTerminate
}

func toolStartEvent(call *tools.Call, permissionText string) events.ToolCallStartEvent {
	return events.NewToolCallStart(call.ID(), call.HumanName(), permissionText)
}

func failedToolResultEvent(call *tools.Call, msg *schema.Message, duration time.Duration) events.ToolResultEvent {
	return toolResultEvent(call, msg, duration, "", nil, false)
}

func failedBindToolResultEvent(tc schema.ToolCall, msg *schema.Message, duration time.Duration) events.ToolResultEvent {
	return events.NewToolResult(tc.ID, tc.Function.Name, msg.Content, duration, "", nil, false)
}

func successToolResultEvent(call *tools.Call, msg *schema.Message, duration time.Duration, summary string, metrics map[string]int) events.ToolResultEvent {
	return toolResultEvent(call, msg, duration, summary, metrics, true)
}

func toolResultEvent(call *tools.Call, msg *schema.Message, duration time.Duration, summary string, metrics map[string]int, ok bool) events.ToolResultEvent {
	return events.NewToolResult(call.ID(), call.HumanName(), msg.Content, duration, summary, metrics, ok)
}
