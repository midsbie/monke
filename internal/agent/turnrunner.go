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
	index  int
	runner *turnRunner
	closed bool
	log    *slog.Logger
}

func newTurnRound(runner *turnRunner, blog *slog.Logger, round int) turnRound {
	log := blog.With("round", round)
	log.Info("round.begin")
	return turnRound{
		index:  round,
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

		exec := newToolCallExecutor(t, &r, resp.ToolCalls)
		exec.Execute()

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

// toolCallExecutor coordinates execution of all tool calls for a single round, delegating per-call
// handling while keeping transcript invariants intact.
type toolCallExecutor struct {
	runner    *turnRunner
	round     *turnRound
	toolCalls []schema.ToolCall
	hasResult []bool
	log       *slog.Logger
}

func newToolCallExecutor(runner *turnRunner, round *turnRound, toolCalls []schema.ToolCall) *toolCallExecutor {
	base := logging.Sub("agent.tool_call", slog.Int("round", round.index))
	base.Debug("tool.calls.process", "tool.calls", len(toolCalls))

	return &toolCallExecutor{
		runner:    runner,
		round:     round,
		toolCalls: toolCalls,
		hasResult: make([]bool, len(toolCalls)),
		log:       base,
	}
}

// Execute runs all tool calls for the round, appending tool result entries and synthesizing any
// missing entries to keep the transcript valid for this turn.
func (e *toolCallExecutor) Execute() {
	e.log.Info("tool.calls.execute.begin")

	for i := range e.toolCalls {
		if e.round.ended() {
			e.log.Info("tool.calls.skipped_due_to_termination", "remaining_calls", len(e.toolCalls)-i)
			break
		}

		e.executeSingle(i)
	}

	// Synthesize tool entries for any tool calls that did not produce a result entry (for
	// example, because execution terminated early). This mirrors validateAndRepair but applies
	// eagerly for the current turn.
	for i, tc := range e.toolCalls {
		if e.hasResult[i] {
			continue
		}

		entry := e.runner.a.makeAbortedToolEntry(tc)
		e.runner.a.appendEntry(entry)
	}

	e.log.Info("tool.calls.execute.end", "stop_reason", e.runner.stopReason)
}

// executeSingle handles a single tool call end-to-end: bind, context preparation, authorization,
// execution, event emission, and transcript updates.
func (e *toolCallExecutor) executeSingle(index int) {
	tc := e.toolCalls[index]
	callLogger := e.log.With(
		"round", e.round.index,
		"call.index", index,
		"tool.call_id", tc.ID,
		"tool.name", tc.Function.Name,
		"tool.type", tc.Type,
	)

	call, err := e.runner.a.toolRegistry.Bind(tc)
	if err != nil {
		logToolCall(callLogger, &tc, err, "tool.prep.error")

		entry := makeToolBindErrorEntry(tc, "prep_error", err.Error())
		e.appendEntry(index, entry)
		e.runner.emit(failedBindToolResultEvent(tc, entry.Message))
		// Error was recorded; allow next tool call to be executed.
		return
	}

	toolName := call.HumanName()

	// Attach execution context for tools that request it.
	// Use contextMessages() instead of assembleContext() to avoid running validateAndRepair(),
	// which would incorrectly flag the current tool call as missing a result (since we haven't
	// executed it yet).
	if _, ok := call.Provider().(tools.ContextualProvider); ok {
		msgs, ctxErr := e.runner.a.contextMessages()
		if ctxErr != nil {
			logToolCall(callLogger, &tc, ctxErr, "tool.context.error")

			entry := makeToolErrorEntry(call, "context_error", ctxErr.Error())
			e.appendEntry(index, entry)
			e.runner.emit(failedToolResultEvent(call, toolName, entry.Message))
			// Do not execute this tool; proceed to the next one.
			return
		}

		counters := countMessagesByRole(msgs)
		callLogger.Debug("tool.context.attached",
			"context_messages", len(msgs),
			"by_role", counters)

		call = call.WithExecutionContext(&tools.ExecutionContext{Messages: msgs})
	}

	// Request authorization using the Authorizer interface with a structured description of the
	// tool call.
	desc, err := call.Description()
	var kind types.ToolKind = types.ToolKindExecute
	var locations []types.ToolLocation
	preview := ""
	// Not handling case for nil desc because err is guaranteed to not be nil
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

	authResult, err := e.runner.auth.Authorize(e.runner.ctx, call)
	if err != nil {
		logToolCall(callLogger, &tc, err, "tool.auth.error")

		entry := makeToolErrorEntry(call, "auth_error", err.Error())
		e.appendEntry(index, entry)
		e.runner.emit(failedToolResultEvent(call, toolName, entry.Message))
		// Error was recorded; allow next tool call to be executed.
		return
	}

	// Log authorization attempt for audit trail
	callLogger.Info("tool.auth.result", "result", authResult)

	switch authResult.Status {
	case ToolAuthApproved:
		if !e.runner.emit(toolStartEvent(call, toolName, preview, kind, locations)) {
			return
		}

		var entry *chat.Entry
		var ev events.ToolResultEvent
		startTime := time.Now()
		result := call.Execute(e.runner.ctx)
		duration := time.Since(startTime)

		switch rr := result.(type) {
		case tools.ToolSuccess:
			entry = makeToolEntry(call, rr.Content, rr.IsTerminating)
			e.appendEntry(index, entry)

			attrs := []any{
				"duration", duration,
				"content.chars", len(rr.Content),
				"terminating", rr.IsTerminating,
			}
			ev = toolResultEvent(call, toolName, entry.Message, rr.Summary, rr.Metrics, types.ContentFormatPlain, true, rr.DisplayMode)
			ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionApproved)
			callLogger.Info("tool.exec.end", enrichMetrics(attrs, rr.Metrics)...)

			// If the tool reported token usage metrics (for example, THINK),
			// add them to the turn's aggregate token usage and surface them
			// to the UI so the stats bar reflects total usage.
			if rr.Usage != nil {
				e.runner.usage.Add(rr.Usage)

				usage := *rr.Usage
				_ = e.runner.emit(events.NewAssistantChunk("", &usage))
			}

			// Terminate if tool explicitly requested it
			if rr.IsTerminating {
				callLogger.Info("tool.requested_termination")
				e.round.end()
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
			e.appendEntry(index, entry)

			ev = failedToolResultEvent(call, toolName, entry.Message)
			ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionApproved)
			callLogger.Error("tool.exec.end", "error", rr.Err, "duration", duration)
		}

		callLogger.Debug("tool.result.appended", "content.chars", len(entry.Message.Content))

		if !e.runner.emit(ev) {
			return
		}

	case ToolAuthDeniedByUser:
		entry := makeToolErrorEntry(call, "denied_by_user", formatAuthErrorReason(authResult))
		e.appendEntry(index, entry)

		ev := failedToolResultEvent(call, toolName, entry.Message)
		ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionDenied)
		if !e.runner.emit(ev) {
			return
		}

		// Hard-stop the reasoning chain on interactive user denies, but allow
		// policy/remembered denies to proceed so the model can adjust plans.
		if authResult.Source == AuthSourceUser {
			e.round.setStopReason(types.StopReasonToolDenied, "tool.denied_by_user.terminating")
			return
		}

	case ToolAuthDeniedPrepError:
		entry := makeToolErrorEntry(call, "input_error", formatAuthErrorReason(authResult))
		e.appendEntry(index, entry)

		ev := failedToolResultEvent(call, toolName, entry.Message)
		ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionDeniedPrepError)
		if !e.runner.emit(ev) {
			return
		}

	default:
		entry := makeToolErrorEntry(call, "denied_unknown_status", "unknown tool authorization status")
		e.appendEntry(index, entry)

		ev := failedToolResultEvent(call, toolName, entry.Message)
		ev.Auth = toolAuthMetaFromResult(authResult, events.ToolAuthDecisionUnknown)
		if !e.runner.emit(ev) {
			return
		}
	}
}

// appendEntry adds the given entry to the transcript and marks the tool call at index as having a
// result.
func (e *toolCallExecutor) appendEntry(index int, entry *chat.Entry) {
	e.runner.a.appendEntry(entry)
	e.hasResult[index] = true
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
