package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/utf8util"
	"github.com/rs/zerolog"
)

type turnRound struct {
	runner *turnRunner
	closed bool
	log    zerolog.Logger
}

func (r *turnRound) error(err string) {
	r.runner.err = err
	r.cancel()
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
		r.log.Info().Msg("round.end")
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
	err        string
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

func (r *turnRunner) run() *Response {
	bl := logging.Sub("agent.turn")

	_ = sendEvent(r.ctx, r.ch, events.NewTurnBegin())
	bl.Info().Msg("turn.begin")

	for round := 1; r.stopReason == types.StopReasonUnknown && round <= r.a.maxRounds; round++ {
		rl := bl.With().Int("round", round).Logger()
		rl.Info().Msg("round.begin")

		tr := turnRound{runner: r, log: rl}

		// Assemble context (includes validation/repair)
		rl.Debug().Msg("context.assemble.start")
		msgs, err := r.a.assembleContext()
		if err != nil {
			rl.Error().Err(err).Msg("context.assemble.error")
			tr.cancel()
			break
		}

		rl.Debug().Msg("context.assemble.ok")

		dumpMessages(rl, round, msgs)

		// Model call with timeout
		roundCtx, roundCancel := context.WithTimeout(r.ctx, r.a.timeout)
		rl.Info().
			Int("messages.count", len(msgs)).
			Int("tools.available", len(r.a.toolRegistry.ToolInfos())).
			Msg("model.generate.start")
		resp, usage, err := r.a.modelClient.Generate(roundCtx, msgs, r.a.toolRegistry.ToolInfos())
		roundCancel()
		if err != nil {
			rl.Error().Err(err).Msg("model.generate.error")
			tr.cancel()
			break
		}

		// Update cumulative usage
		r.usage.Input += usage.Input
		r.usage.Cached += usage.Cached
		r.usage.Output += usage.Output

		rl.Info().
			Int("tokens.input", usage.Input).
			Int("tokens.cached", usage.Cached).
			Int("tokens.output", usage.Output).
			Int("content.chars", len(resp.Content)).
			Int("tool.calls", len(resp.ToolCalls)).
			Str("content.preview", utf8util.Ellipsis(resp.Content, 50)).
			Msg("model.generate.end")

		// Emit assistant output with usage bundled in the same event
		text := modelclient.TextFromMessage(resp)
		if !sendEvent(r.ctx, r.ch, events.NewAssistantChunk(text, &r.usage)) {
			rl.Info().Msg("event.emit.cancelled")
			tr.cancel()
			break
		}
		rl.Debug().Msg("assistant.chunk.emit")

		// Append assistant message to transcript
		assistantMsg := &chat.Message{
			ID:   chat.GenerateTurnID(),
			Data: resp,
			Meta: chat.Meta{CreatedAt: time.Now(), Usage: &usage},
		}
		if appendErr := r.a.store.Append(assistantMsg); appendErr != nil {
			rl.Error().Err(appendErr).Msg("transcript.append.error")
			tr.cancel()
			break
		}
		rl.Debug().Msg("transcript.append.ok")

		// If there are no tool calls, end the turn.
		if !hasToolCalls(resp) {
			rl.Info().Msg("tool.calls.none")
			tr.end()
			break
		}

		// Execute tool calls with authorization
		rl.Info().Int("tool.calls", len(resp.ToolCalls)).Msg("tool.calls.process")
		endTurn := r.executeToolCalls(round, resp.ToolCalls)
		if endTurn {
			tr.end()
			break
		}

		tr.close()
	}

	// Max rounds reached is assumed if stop reason is still unknown at this point
	if r.stopReason == types.StopReasonUnknown {
		bl.Info().Msg("turn.max_rounds.reached")
		r.stopReason = types.StopReasonMaxTurnExceeded
	}

	_ = sendEvent(r.ctx, r.ch, events.NewTurnEnd(r.stopReason))
	bl.Info().
		Str("stop.reason", r.stopReason.String()).
		Int("tokens.input", r.usage.Input).
		Int("tokens.cached", r.usage.Cached).
		Int("tokens.output", r.usage.Output).
		Msg("turn.end")

	return &Response{StopReason: r.stopReason, Usage: r.usage}
}

// executeToolCalls processes tool calls with authorization from the client
// Returns whether the reasoning chain should terminate
func (r *turnRunner) executeToolCalls(round int, toolCalls []schema.ToolCall) bool {
	base := logging.Sub("agent.tool_call",
		func(l zerolog.Context) zerolog.Context { return l.Int("round", round) })
	base.Debug().Int("tool.calls", len(toolCalls)).Msg("tool.calls.process")

	shouldTerminate := false
	for i, toolCall := range toolCalls {
		callLogger := toolCallLogger(base, round, i, toolCall)

		tp, args, err := r.a.toolRegistry.PrepareToolCall(toolCall)
		if err != nil {
			logToolCall(callLogger, &toolCall, err, "tool.prep.error")

			schemaMsg := r.a.appendToolError(toolCall, "prep_error", err.Error())
			if !sendEvent(r.ctx, r.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		// Request authorization using the Authorizer interface
		preview, err := tp.Preview(r.ctx, args)
		if err != nil {
			logToolCall(callLogger, &toolCall, err, "tool.preview.error")
			preview = fmt.Sprintf("Preview unavailable: %v", err)
		} else {
			// Preparation succeeded; log args and preview at Debug level
			logToolCall(callLogger, &toolCall, "tool.prep.ok")
			callLogger.Debug().
				Int("preview.len", len(preview)).
				Str("preview.preview", redact(preview, 160)).
				Msg("tool.preview.ok")
		}

		authResult, err := r.auth.Authorize(r.ctx, tp, preview, toolCall.ID)
		if err != nil {
			logToolCall(callLogger, &toolCall, err, "tool.auth.error")

			schemaMsg := r.a.appendToolError(toolCall, "auth_error", err.Error())
			if !sendEvent(r.ctx, r.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		switch authResult.Status {
		case ToolAuthApproved:
			if !sendEvent(r.ctx, r.ch, events.NewToolCallStart(toolCall.ID, toolCall.Function.Name, preview)) {
				return true
			}

			// Execute the authorized tool
			callLogger.Info().
				Str("auth.status", "approved").
				Msg("tool.auth.approved")

			callLogger.Info().Msg("tool.exec.start")

			var schemaMsg *schema.Message
			var summary string
			var metrics map[string]int
			var ok bool

			startTime := time.Now()
			result := r.a.toolRegistry.ExecuteToolCall(r.ctx, toolCall)
			duration := time.Since(startTime)

			switch rr := result.(type) {
			case tools.ToolSuccess:
				schemaMsg = r.a.appendToolMsg(toolCall, rr.Content, rr.IsTerminating)
				summary = rr.Summary
				metrics = rr.Metrics
				ok = true
				ev := callLogger.Info().
					Dur("duration", duration).
					Int("content.chars", len(rr.Content)).
					Bool("terminating", rr.IsTerminating)
				ev = enrichMetrics(ev, metrics)
				ev.Msg("tool.exec.end")

				// Check if this tool result should terminate the reasoning chain
				if rr.IsTerminating {
					shouldTerminate = true
				}

			case tools.ToolFailure:
				content := fmt.Sprintf("Tool execution error:\n%s", rr.Err.Error())
				if rr.PartialContent != "" {
					content = fmt.Sprintf("Tool execution error:\n%s\n\nPartial output:\n%s", rr.Err.Error(), rr.PartialContent)
				}
				schemaMsg = r.a.appendToolMsg(toolCall, content, false)
				summary = rr.Summary
				callLogger.Error().
					Err(rr.Err).
					Dur("duration", duration).
					Msg("tool.exec.end")
			}

			callLogger.Debug().
				Int("content.chars", len(schemaMsg.Content)).
				Msg("tool.result.appended")

			if !sendEvent(r.ctx, r.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, duration, summary, metrics, ok)) {
				return true
			}

		case ToolAuthDeniedByUser:
			schemaMsg := r.a.appendToolError(toolCall, "denied_by_user", authResult.Reason)

			callLogger.Info().
				Str("auth.status", "denied").
				Str("auth.reason", authResult.Reason).
				Msg("tool.auth.denied")

			if !sendEvent(r.ctx, r.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

		case ToolAuthDeniedPrepError:
			schemaMsg := r.a.appendToolError(toolCall, "input_error", authResult.Reason)

			callLogger.Error().
				Err(authResult.Err).
				Str("auth.status", "error").
				Str("auth.reason", authResult.Reason).
				Msg("tool.auth.error")

			if !sendEvent(r.ctx, r.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

		default:
			schemaMsg := r.a.appendToolError(toolCall, "denied_unknown_status", "unknown tool authorization status")

			callLogger.Warn().
				Int("auth.status_code", int(authResult.Status)).
				Msg("tool.auth.unknown_status")

			if !sendEvent(r.ctx, r.ch, events.NewToolResult(toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}
		}
	}

	return shouldTerminate
}
