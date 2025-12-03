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

// setStopReason attempts to set the stop reason if not already set.
// Returns true if the reason was set, false if already ended.
// Logs all attempts for debugging.
func (r *turnRound) setStopReason(reason types.StopReason, logMsg string, attrs ...any) bool {
	return r.runner.setStopReason(r.log, reason, logMsg, attrs...)
}

// ended returns true if the turn has a terminal stop reason set.
func (r *turnRound) ended() bool {
	return r.runner.stopReason != types.StopReasonNone
}

func (r *turnRound) fail(err error) {
	r.runner.err = err
	r.setStopReason(types.StopReasonError, "round.failed", "error", err)
	r.close()
}

func (r *turnRound) cancel() {
	r.setStopReason(types.StopReasonCancelled, "round.cancelled")
	r.close()
}

func (r *turnRound) end() {
	// Natural end - only set if nothing more specific already set
	r.setStopReason(types.StopReasonEndTurn, "round.ended")
	r.close()
}

func (r *turnRound) close() {
	if !r.closed {
		r.log.Info("round.end", "final_stop_reason", r.runner.stopReason)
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
		stopReason: types.StopReasonNone,
	}
}

// setStopReason attempts to set the stop reason if not already set.
// Returns true if the reason was set, false if already ended.
// Logs all attempts for debugging when a non-nil logger is provided.
func (t *turnRunner) setStopReason(log *slog.Logger, reason types.StopReason, logMsg string, attrs ...any) bool {
	if t.stopReason == types.StopReasonNone {
		t.stopReason = reason
		if log != nil && logMsg != "" {
			allAttrs := append([]any{"stop_reason", reason}, attrs...)
			log.Info(logMsg, allAttrs...)
		}
		return true
	}

	if log != nil {
		log.Warn("attempted to set stop reason on already-ended turn",
			"attempted_reason", reason,
			"existing_reason", t.stopReason)
	}
	return false
}

func (t *turnRunner) run() (*Response, error) {
	bl := logging.Sub("agent.turn")

	_ = t.emit(events.NewTurnBegin())
	bl.Info("turn.begin")

	for round := 1; t.stopReason == types.StopReasonNone && round <= t.a.maxRounds; round++ {
		r := newTurnRound(t, bl, round)

		r.log.Debug("context.assemble.begin")
		msgs, metrics, err := t.a.assembleContext()
		if err != nil {
			r.log.Error("context.assemble.error", "error", err)
			r.fail(err)
			break
		}

		r.log.Debug("context.assemble.end",
			"duration", metrics.Duration,
			"total_messages", metrics.TotalMessages,
			"by_role", metrics.ByRole)
		dumpMessages(r.log, msgs)

		// Model streaming call with timeout
		roundCtx, roundCancel := context.WithTimeout(t.ctx, t.a.timeout)
		toolInfos := []*schema.ToolInfo(nil)
		if t.a.toolsEnabled {
			toolInfos = t.a.toolRegistry.ToolInfos()
		}
		r.log.Info("model.stream.begin",
			"messages.count", len(msgs),
			"tools.available", len(toolInfos))
		stream, err := t.a.modelClient.Stream(roundCtx, msgs, toolInfos)
		if err != nil {
			roundCancel()
			r.log.Error("model.stream.error", "error", err)
			agentErr := &AgentError{
				Code:    events.ErrorCodeModelGenerationFailed,
				Source:  events.ErrorSourceModel,
				Summary: "The model failed to generate a response. Please check your model configuration and API key.",
				Detail:  "",
				Cause:   err,
				Context: map[string]string{},
			}
			r.fail(agentErr)
			break
		}
		defer stream.Close()
		defer roundCancel()

		// Stream chunks and accumulate response
		acc := NewResponseAccumulator()
		throttler := NewChunkThrottler(t.pub, 10)

		for {
			chunk, recvErr := stream.Recv()
			if recvErr == io.EOF {
				break
			}
			if recvErr != nil {
				r.log.Error("model.stream.recv.error", "error", recvErr)
				agentErr := &AgentError{
					Code:    events.ErrorCodeModelStreamFailed,
					Source:  events.ErrorSourceModel,
					Summary: "The model stream encountered an error.",
					Detail:  "",
					Cause:   recvErr,
					Context: map[string]string{},
				}
				r.fail(agentErr)
				break
			}

			usage := acc.Add(chunk)
			text := modelclient.TextFromMessage(chunk)
			if !throttler.Add(t.ctx, text, usage) {
				r.log.Info("event.emit.cancelled")
				r.cancel()
				break
			}
		}

		if !throttler.Flush(t.ctx) {
			r.log.Info("event.emit.cancelled")
			r.cancel()
		}

		resp := acc.Result()
		ru := acc.Usage()
		t.usage.Add(&ru)

		if r.ended() {
			break
		}

		if resp == nil {
			r.log.Warn("model.stream.empty: received no chunks from model")
			agentErr := &AgentError{
				Code:    events.ErrorCodeModelEmptyStream,
				Source:  events.ErrorSourceModel,
				Summary: "The model returned an empty response.",
				Detail:  "",
				Cause:   nil,
				Context: map[string]string{},
			}
			r.fail(agentErr)
			break
		}

		r.log.Info("model.stream.end",
			"usage", ru,
			"content.chars", len(resp.Content),
			"tool.calls", len(resp.ToolCalls),
			"content.preview", utf8util.Ellipsis(resp.Content, 50))

		// Append assistant message to transcript
		assistantEntry := chat.NewAssistantEntry(chat.GenerateTurnID(), resp, ru)
		if appendErr := t.a.store.Append(assistantEntry); appendErr != nil {
			r.log.Error("transcript.append.error", "error", appendErr)
			r.cancel()
			break
		}
		r.log.Debug("transcript.append.ok")

		// End the turn if there are no tool calls; otherwise, execute calls.
		if len(resp.ToolCalls) < 1 {
			r.log.Info("tool.calls.none")
			r.end()
			break
		}

		r.log.Info("tool.calls.process", "tool.calls", len(resp.ToolCalls))
		t.executeToolCalls(&r, round, resp.ToolCalls)
		r.close()

		if r.ended() {
			break
		}
	}

	// Max rounds reached is assumed if stop reason is still unknown at this point
	if t.stopReason == types.StopReasonNone {
		bl.Info("turn.max_rounds.reached")
		t.stopReason = types.StopReasonMaxTurnExceeded
	}

	_ = t.emit(events.NewTurnEnd(t.stopReason))
	bl.Info("turn.end", "stop.reason", t.stopReason.String(), "usage", t.usage)
	return &Response{StopReason: t.stopReason, Usage: t.usage}, t.err
}

// executeToolCalls processes tool calls with authorization from the client.
// It uses r.setStopReason() to signal termination when needed. Callers should check r.ended()
// after returning to determine if the turn should end.
//
// FIXME(1): Must make sure to append tool calls even if they error out! This is not happening at the
// moment, and can cause the transcript to be missing tool call entries. Missing entries can result
// in the following turn failing. Note, however, that we call t.a.assembleContext() at the start of
// the turn, which validates and repairs the transcript. It's still better to always append tool
// call entries even if they error out, and leave the transcript in a valid state. One possible fix
// might be to move each tool call execution into its own function and handle terminations
// gracefully in the main loop here.
//
// FIXME(2): Investigate whether we should return immediately on certain errors; the LLM may be able
// to recover from some tool call errors.
//
// FIXME(3): Refactor t.emit as as turnRunner method to prevent passing t.pub.
func (t *turnRunner) executeToolCalls(r *turnRound, round int, toolCalls []schema.ToolCall) {
	base := logging.Sub("agent.tool_call", slog.Int("round", round))
	base.Debug("tool.calls.process", "tool.calls", len(toolCalls))

	for i, tc := range toolCalls {
		// Check if turn already ended (e.g., previous tool set stopReason)
		if r.ended() {
			base.Info("tool.calls.skipped_due_to_termination",
				"remaining_calls", len(toolCalls)-i,
				"stop_reason", t.stopReason)
			return
		}

		callLogger := toolCallLogger(base, round, i, tc)

		call, err := t.a.toolRegistry.Bind(tc)
		if err != nil {
			logToolCall(callLogger, &tc, err, "tool.prep.error")

			entry := makeToolBindErrorEntry(tc, "prep_error", err.Error())
			t.a.appendEntry(entry)
			if !t.emit(failedBindToolResultEvent(tc, entry.Message)) {
				return
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		toolName := call.HumanName()

		// Attach execution context for tools that request it.
		// Use contextMessages() instead of assembleContext() to avoid running
		// validateAndRepair(), which would incorrectly flag the current tool call as
		// missing a result (since we haven't executed it yet).
		if _, ok := call.Provider().(tools.ContextualProvider); ok {
			msgs, ctxErr := t.a.contextMessages()
			if ctxErr != nil {
				logToolCall(callLogger, &tc, ctxErr, "tool.context.error")

				entry := makeToolErrorEntry(call, "context_error", ctxErr.Error())
				t.a.appendEntry(entry)
				if !t.emit(failedToolResultEvent(call, toolName, entry.Message)) {
					return
				}

				// Do not execute this tool; proceed to the next one.
				continue
			}

			counters := countMessagesByRole(msgs)
			callLogger.Debug("tool.context.attached",
				"context_messages", len(msgs),
				"by_role", counters)

			call = call.WithExecutionContext(&tools.ExecutionContext{Messages: msgs})
		}

		// Request authorization using the Authorizer interface with a structured
		// description of the tool call.
		desc, err := call.Description()
		var kind types.ToolKind = types.ToolKindExecute
		var locations []types.ToolLocation
		preview := ""
		if err != nil {
			logToolCall(callLogger, &tc, err, "tool.describe.error")
			preview = fmt.Sprintf("Preview text unavailable: %v", err)
		} else if desc != nil {
			if desc.Title != "" {
				toolName = desc.Title
			}
			preview = desc.Preview
			if desc.Kind != "" {
				kind = desc.Kind
			}
			if len(desc.Locations) > 0 {
				locations = desc.Locations
			}
		}

		// Preparation succeeded; log args and preview text at Debug level
		logToolCall(callLogger, &tc, "tool.prep.ok")
		callLogger.Debug("tool.preview.ok",
			"preview.len", len(preview),
			"preview.text", redact(preview, 160))

		authResult, err := t.auth.Authorize(t.ctx, call)
		if err != nil {
			logToolCall(callLogger, &tc, err, "tool.auth.error")

			entry := makeToolErrorEntry(call, "auth_error", err.Error())
			t.a.appendEntry(entry)
			if !t.emit(failedToolResultEvent(call, toolName, entry.Message)) {
				return
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		// Log authorization attempt for audit trail
		callLogger.Info("tool.auth.result", "result", authResult)

		switch authResult.Status {
		case ToolAuthApproved:
			if !t.emit(toolStartEvent(call, toolName, preview, kind, locations)) {
				return
			}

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
				displayMode := rr.DisplayMode
				if displayMode == 0 {
					displayMode = types.ToolDisplayFull
				}
				ev = toolResultEvent(call, toolName, entry.Message, rr.Summary, rr.Metrics, types.ContentFormatPlain, true, displayMode)
				ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionApproved)
				callLogger.Info("tool.exec.end", enrichMetrics(attrs, rr.Metrics)...)

				// If the tool reported token usage metrics (for example, THINK),
				// add them to the turn's aggregate token usage and surface them
				// to the UI so the stats bar reflects total usage.
				if rr.Usage != nil {
					t.usage.Add(rr.Usage)

					usage := *rr.Usage
					_ = t.emit(events.NewAssistantChunk("", &usage))
				}

				// Terminate if tool explicitly requested it
				if rr.IsTerminating {
					callLogger.Info("tool.requested_termination")
					r.end()
					return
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
				ev = failedToolResultEvent(call, toolName, entry.Message)
				ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionApproved)
				callLogger.Error("tool.exec.end", "error", rr.Err, "duration", duration)
			}

			callLogger.Debug("tool.result.appended", "content.chars", len(entry.Message.Content))

			if !t.emit(ev) {
				return
			}

		case ToolAuthDeniedByUser:
			entry := makeToolErrorEntry(call, "denied_by_user", formatAuthErrorReason(authResult))
			t.a.appendEntry(entry)
			ev := failedToolResultEvent(call, toolName, entry.Message)
			ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionDenied)
			if !t.emit(ev) {
				return
			}

			// Hard-stop the reasoning chain on interactive user denies, but allow
			// policy/remembered denies to proceed so the model can adjust plans.
			if authResult.Source == AuthSourceUser {
				r.setStopReason(types.StopReasonToolDenied, "tool.denied_by_user.terminating")
				return
			}

		case ToolAuthDeniedPrepError:
			entry := makeToolErrorEntry(call, "input_error", formatAuthErrorReason(authResult))
			t.a.appendEntry(entry)
			ev := failedToolResultEvent(call, toolName, entry.Message)
			ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionDeniedPrepError)
			if !t.emit(ev) {
				return
			}

		default:
			entry := makeToolErrorEntry(call, "denied_unknown_status", "unknown tool authorization status")
			t.a.appendEntry(entry)
			ev := failedToolResultEvent(call, toolName, entry.Message)
			ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionUnknown)
			if !t.emit(ev) {
				return
			}
		}
	}
}

func (t *turnRunner) emit(ev events.Event) bool {
	log := logging.Sub("agent.turn")

	if t.pub == nil {
		t.setStopReason(log, types.StopReasonCancelled,
			"event.publish.failed",
			"event_type", fmt.Sprintf("%T", ev),
			"reason", "no_publisher")
		return false
	}

	if ok := t.pub.Publish(t.ctx, ev); ok {
		return true
	}

	t.setStopReason(log, types.StopReasonCancelled,
		"event.publish.failed",
		"event_type", fmt.Sprintf("%T", ev))
	return false
}

func toolStartEvent(call *tools.Call, name, preview string, kind types.ToolKind, locations []types.ToolLocation) events.ToolCallStartEvent {
	return events.NewToolCallStart(call.ID(), name, preview, kind, locations)
}

func failedToolResultEvent(call *tools.Call, name string, msg *schema.Message) events.ToolResultEvent {
	return toolResultEvent(call, name, msg, "", nil, types.ContentFormatPlain, false, types.ToolDisplayFull)
}

func failedBindToolResultEvent(tc schema.ToolCall, msg *schema.Message) events.ToolResultEvent {
	return events.NewToolResult(tc.ID, tc.Function.Name, msg.Content, "", nil, types.ContentFormatPlain, false, types.ToolDisplayFull)
}

func toolResultEvent(call *tools.Call, name string, msg *schema.Message, summary string, metrics map[string]int, format types.ContentFormat, ok bool, displayMode types.ToolDisplayMode) events.ToolResultEvent {
	return events.NewToolResult(call.ID(), name, msg.Content, summary, metrics, format, ok, displayMode)
}

// toolAuthMetaFromResult maps an AuthorizationResult and a high-level decision
// into a ToolAuthMeta suitable for attaching to ToolResultEvent.Auth.
func toolAuthMetaFromResult(res AuthorizationResult, decision events.ToolAuthDecision) *events.ToolAuthMeta {
	var source events.ToolAuthSource
	switch res.Source {
	case AuthSourceUser:
		source = events.ToolAuthSourceUser
	case AuthSourcePolicy:
		source = events.ToolAuthSourcePolicy
	case AuthSourceRemembered:
		source = events.ToolAuthSourceRemembered
	default:
		source = events.ToolAuthSourceUnknown
	}

	return &events.ToolAuthMeta{
		Decision: decision,
		Remember: res.Remember,
		Source:   source,
	}
}

// formatAuthErrorReason synthesizes a human-readable reason for an authorization
// failure from a typed AuthorizationResult. It is advisory and used only for
// tool error entries.
func formatAuthErrorReason(res AuthorizationResult) string {
	switch res.Status {
	case ToolAuthDeniedByUser:
		switch res.Source {
		case AuthSourcePolicy:
			return "denied by policy"
		case AuthSourceRemembered:
			return "denied (remembered)"
		case AuthSourceUser:
			return "denied by user"
		default:
			return "denied"
		}
	case ToolAuthDeniedPrepError:
		if res.Err != nil {
			return res.Err.Error()
		}
		return "authorization preparation error"
	default:
		if res.Err != nil {
			return res.Err.Error()
		}
		return "authorization failed"
	}
}
