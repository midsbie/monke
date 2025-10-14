package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/utf8util"
	"github.com/rs/zerolog/log"
)

// TODO: make configurable
const mainSystemPrompt = "agent"
const defaultMaxRounds = 100
const defaultTimeout = 180 * time.Second

// Agent orchestrates tool-calling loops and manages conversation flow.
// It is the single source of truth for conversation state.
// Dependencies are defined as minimal interfaces (consumer defines interfaces).
type Agent struct {
	modelClient   ModelGenerator
	toolRegistry  *tools.Registry
	promptLoader  *prompts.Loader
	store         TranscriptStore
	maxRounds     int
	timeout       time.Duration
	systemPrompts map[string]string
}

// Config holds agent configuration
type Config struct {
	MaxRounds int
	Timeout   time.Duration
}

// Response contains the final result of a conversation
type Response struct {
	StopReason types.StopReason
	Usage      types.TokenUsage
}

// Stream handle allowing consumers to range over events and wait for a final summary
type Stream struct {
	C      <-chan events.Event
	cancel context.CancelFunc
	wait   func() (*Response, error) // blocks until stream completes
}

func (s *Stream) Cancel()                  { s.cancel() }
func (s *Stream) Wait() (*Response, error) { return s.wait() }

// NewAgent creates a new agent with the given dependencies.
// Accepts concrete implementations but depends on minimal interfaces internally.
func NewAgent(modelClient ModelGenerator, toolRegistry *tools.Registry,
	promptLoader *prompts.Loader, store TranscriptStore, config *Config) (*Agent, error) {
	log.Debug().Msg("Creating new agent")

	if store == nil {
		return nil, fmt.Errorf("transcript store cannot be nil")
	}

	if config == nil {
		config = &Config{
			MaxRounds: defaultMaxRounds,
			Timeout:   defaultTimeout,
		}
	}
	// The following purposely not in an else block
	if config.MaxRounds <= 0 {
		config.MaxRounds = defaultMaxRounds
	}
	if config.Timeout == 0 {
		config.Timeout = defaultTimeout
	}

	sps := make(map[string]string)
	sp, err := resolveSystemPrompt(promptLoader, mainSystemPrompt)
	if err != nil {
		return nil, err
	}
	sps[mainSystemPrompt] = sp

	return &Agent{
		modelClient:   modelClient,
		toolRegistry:  toolRegistry,
		promptLoader:  promptLoader,
		store:         store,
		maxRounds:     config.MaxRounds,
		timeout:       config.Timeout,
		systemPrompts: sps,
	}, nil
}

// ClearTranscript resets the conversation history
func (a *Agent) ClearTranscript() error {
	log.Info().Msg("Clearing transcript")
	return a.store.Reset()
}

// validateAndRepair ensures transcript invariants before model calls
// Scans for assistant messages with tool_calls that lack matching tool results
// and synthesizes error tool messages for any missing tool_call_ids
func (a *Agent) validateAndRepair() {
	msgs := a.store.Context()

	// Track which tool call IDs have corresponding tool results
	toolCallsSeen := make(map[string]bool)

	// First pass: record all tool result messages
	for _, msg := range msgs {
		if msg.Role == schema.Tool && msg.ToolCallID != "" {
			toolCallsSeen[msg.ToolCallID] = true
		}
	}

	// Second pass: find assistant messages with unmatched tool calls
	var fixups []*chat.Message
	for i, msg := range msgs {
		if msg.Role != schema.Assistant || len(msg.ToolCalls) <= 0 {
			continue
		}

		// Check for missing tool results
		for _, tc := range msg.ToolCalls {
			if toolCallsSeen[tc.ID] {
				continue
			}

			// Missing tool result - synthesize an error message
			fixup := makeToolErrorMsg(tc, "incomplete_previous_turn", "tool call aborted")
			fixups = append(fixups, fixup)
			toolCallsSeen[tc.ID] = true

			log.Warn().
				Str("tool.name", tc.Function.Name).
				Str("tool_call_id", tc.ID).
				Int("msg_index", i).
				Msg("Validator repaired missing tool result message")
		}
	}

	if len(fixups) > 0 {
		if err := a.store.Append(fixups...); err != nil {
			log.Error().Err(err).Msg("Failed to append repair fixups to store")
		}
	}
}

// StreamWithToolExecution starts a conversation turn with tool execution capabilities
// It appends the user message, validates/repairs the transcript, and begins the agent loop.
func (a *Agent) StreamWithToolExecution(ctx context.Context, userText string, auth Authorizer) (*Stream, error) {
	// Append user message to transcript
	userMsg := chat.NewUserMessage(chat.GenerateTurnID(), userText, time.Now())
	if err := a.store.Append(userMsg); err != nil {
		return nil, fmt.Errorf("failed to append user message: %w", err)
	}

	log.Info().Str("user_msg_id", string(userMsg.ID)).Msg("User message appended to transcript")

	ch := make(chan events.Event, 8)
	use := types.TokenUsage{}
	ctx, cancel := context.WithCancel(ctx)

	waitCh := make(chan struct{})
	var finalResp *Response
	var finalErr error

	go func() {
		defer close(ch)
		defer close(waitCh)
		defer cancel()

		round := 1

		bail := func(e error, code events.ErrorCode, userMessage string) {
			// Log concrete error internally with full context
			log.Error().
				Err(e).
				Int("round", round).
				Str("error.code", string(code)).
				Msg("Agent error occurred")

			// Emit structured error event
			ch <- evError(round, code, userMessage, nil)
			finalErr = e
		}

		for ; round <= a.maxRounds; round++ {
			msgs, err := a.assembleContext()
			if err != nil {
				bail(err, events.ErrorCodeContextAssembly, "Failed to prepare conversation context")
				return
			}

			dumpMessages(round, msgs)

			roundCtx, roundCancel := context.WithTimeout(ctx, a.timeout)
			resp, usage, err := a.modelClient.Generate(roundCtx, msgs, a.toolRegistry.ToolInfos())
			roundCancel()

			if err != nil {
				bail(err, events.ErrorCodeModelGeneration, "Model API request failed")
				return
			}

			// Update cumulative usage
			use.Input += usage.Input
			use.Cached += usage.Cached
			use.Output += usage.Output

			log.Debug().
				Int("round", round).
				Int("tokens.input", usage.Input).
				Int("tokens.cached", usage.Cached).
				Int("tokens.output", usage.Output).
				Int("content.chars", len(resp.Content)).
				Int("tool.calls", len(resp.ToolCalls)).
				Str("content", utf8util.Ellipsis(resp.Content, 50)).
				Msg("Model response received")

			// Emit assistant output in ACP-aligned chunk/done form and usage
			text := modelclient.TextFromMessage(resp)
			ch <- evAssistantChunk(round, text)
			ch <- evAssistantDone(round, use)
			// Keep UsageUpdate during transition
			ch <- evUsageUpdate(round, use)

			// Append assistant message to transcript store
			assistantMsg := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: resp,
				Meta: chat.Meta{
					CreatedAt: time.Now(),
					Usage:     &usage,
				},
			}
			if appendErr := a.store.Append(assistantMsg); appendErr != nil {
				bail(appendErr, events.ErrorCodeStoreWrite, "Failed to save assistant message")
				return
			}

			if !hasToolCalls(resp) {
				finalResp = &Response{StopReason: types.StopReasonEndTurn, Usage: use}
				ch <- evTerminated(round, types.StopReasonEndTurn)
				return
			}

			// Execute tool calls with authorization
			shouldTerminate := a.executeToolCallsWithAuth(ctx, ch, round, resp.ToolCalls, auth)
			if shouldTerminate {
				finalResp = &Response{StopReason: types.StopReasonEndTurn, Usage: use}
				ch <- evTerminated(round, types.StopReasonEndTurn)
				return
			}
		}

		// Max rounds reached
		finalResp = &Response{StopReason: types.StopReasonMaxTurnExceeded, Usage: use}
		ch <- evTerminated(round, types.StopReasonMaxTurnExceeded)
	}()

	startTime := time.Now()
	return &Stream{
		C:      ch,
		cancel: cancel,
		wait: func() (*Response, error) {
			log.Debug().Msg("Waiting for conclusion of agent loop")
			<-waitCh
			duration := time.Since(startTime)
			log.Debug().
				Int("duration.ms", int(duration.Milliseconds())).
				Msg("Agent loop concluded")
			return finalResp, finalErr
		},
	}, nil
}

// assembleContext validates/repairs transcript invariants and returns the full message context
func (a *Agent) assembleContext() ([]*schema.Message, error) {
	sp, ok := a.systemPrompts[mainSystemPrompt]
	if !ok {
		return nil, fmt.Errorf("no system prompt configured for agent")
	}

	// Must be called _before_ assembling context
	a.validateAndRepair()

	msgs := a.store.Context()
	if sp != "" {
		msgs = append([]*schema.Message{schema.SystemMessage(sp)}, msgs...)
	}
	return msgs, nil
}

// executeToolCallsWithAuth processes tool calls with authorization from the client
// Returns whether the reasoning chain should terminate
func (a *Agent) executeToolCallsWithAuth(
	ctx context.Context, eventCh chan<- events.Event, round int, toolCalls []schema.ToolCall, auth Authorizer) bool {
	log.Debug().Int("tool.calls", len(toolCalls)).Msg("Processing tool calls with authorization")

	// This flag turns true when a tool call indicates the *reasoning* chain should
	// terminate. However, note that the *tool call* chain must still complete since each call
	// requires a result.
	shouldTerminate := false
	for _, toolCall := range toolCalls {
		tp, args, err := a.toolRegistry.PrepareToolCall(toolCall)
		if err != nil {
			dumpToolCall(&toolCall, err, "Failed to prepare tool call")

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Err(err).
				Msg("Synthesized tool error message for preparation failure")

			schemaMsg := a.appendToolError(toolCall, "prep_error", err.Error())
			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		dumpToolCall(&toolCall, "Prepared tool call")

		// Request authorization using the Authorizer interface
		preview, err := tp.Preview(ctx, args)
		if err != nil {
			log.Warn().Err(err).Str("tool.name", toolCall.Function.Name).Msg("Preview generation failed")
			preview = fmt.Sprintf("Preview unavailable: %v", err)
		}

		authResult, err := auth.Authorize(ctx, tp, preview, toolCall.ID)
		if err != nil {
			log.Error().Err(err).Str("tool.name", toolCall.Function.Name).Msg("Authorization failed")

			schemaMsg := a.appendToolError(toolCall, "auth_error", err.Error())
			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

			// Not bailing out here to allow next tool call to be executed.  Error was
			// recorded and LLM is expected to determine next steps.
			continue
		}

		switch authResult.Status {
		case ToolAuthApproved:
			if sendEvent(ctx, eventCh, evToolCallStart(round, toolCall.ID, toolCall.Function.Name, preview)) {
				return true
			}

			// Execute the authorized tool
			log.Debug().
				Str("tool.name", toolCall.Function.Name).
				Msg("Executing authorized tool")

			var schemaMsg *schema.Message
			var summary string
			var metrics map[string]int
			var ok bool

			startTime := time.Now()
			result := a.toolRegistry.ExecuteToolCall(ctx, toolCall)
			duration := time.Since(startTime)

			switch r := result.(type) {
			case tools.ToolSuccess:
				schemaMsg = a.appendToolMsg(toolCall, r.Content, r.IsTerminating)
				summary = r.Summary
				metrics = r.Metrics
				ok = true
				log.Debug().
					Str("tool.name", toolCall.Function.Name).
					Int("content.chars", len(r.Content)).
					Msg("Tool executed successfully")

				// Check if this tool result should terminate the reasoning chain
				if r.IsTerminating {
					log.Debug().
						Str("tool.name", toolCall.Function.Name).
						Msg("Tool result indicates termination of reasoning chain")
					shouldTerminate = true
				}

			case tools.ToolFailure:
				content := fmt.Sprintf("Tool execution error:\n%s", r.Err.Error())
				if r.PartialContent != "" {
					content = fmt.Sprintf("Tool execution error:\n%s\n\nPartial output:\n%s", r.Err.Error(), r.PartialContent)
				}
				schemaMsg = a.appendToolMsg(toolCall, content, false)
				summary = r.Summary
				log.Error().
					Err(r.Err).
					Str("tool.name", toolCall.Function.Name).
					Msg("Tool execution failed")
			}

			log.Debug().Str("tool.name", toolCall.Function.Name).
				Int("content.chars", len(schemaMsg.Content)).
				Msg("Tool result appended to transcript")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.ID, toolCall.Function.Name, schemaMsg.Content, duration, summary, metrics, ok)) {
				return true
			}

		case ToolAuthDeniedByUser:
			schemaMsg := a.appendToolError(toolCall, "denied_by_user", authResult.Reason)

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Str("reason", authResult.Reason).
				Msg("Synthesized tool error message for user denial")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

		case ToolAuthDeniedPrepError:
			schemaMsg := a.appendToolError(toolCall, "input_error", authResult.Reason)

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Str("reason", authResult.Reason).
				Err(authResult.Err).
				Msg("Synthesized tool error message for input error")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}

		default:
			schemaMsg := a.appendToolError(toolCall, "denied_unknown_status", "unknown tool authorization status")

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Int("status", int(authResult.Status)).
				Msg("Synthesized tool error message for unknown status")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.ID, toolCall.Function.Name, schemaMsg.Content, 0, "", nil, false)) {
				return true
			}
		}
	}

	return shouldTerminate
}

// resolveSystemPrompt resolves the system prompt from config
func resolveSystemPrompt(promptLoader *prompts.Loader, name string) (string, error) {
	if promptLoader == nil {
		return "", fmt.Errorf("No prompt loader given")
	}

	prompt, err := promptLoader.Get(name)
	if err != nil {
		log.Error().Err(err).Str("name", name).Msg("Failed to load system prompt")
		return "", fmt.Errorf("failed to load system prompt: %w", err)
	}

	log.Info().Str("name", name).Msg("System prompt loaded")
	return prompt, nil
}

// hasToolCalls checks if a message contains tool calls
func hasToolCalls(msg *schema.Message) bool {
	return msg != nil && len(msg.ToolCalls) > 0
}

// appendToolMsg appends a tool message to the store and returns the schema message
func (a *Agent) appendToolMsg(tc schema.ToolCall, content string, terminating bool) *schema.Message {
	toolMsg := makeToolMsg(tc, content, terminating)
	if err := a.store.Append(toolMsg); err != nil {
		log.Error().Err(err).Msg("Failed to append tool message")
	}
	return toolMsg.Data
}

// appendToolError appends a tool error message to the store and returns the schema message
func (a *Agent) appendToolError(tc schema.ToolCall, code, reason string) *schema.Message {
	return a.appendToolMsg(tc, fmt.Sprintf(`{"error":%q,"reason":%q}`, code, reason), false)
}

// makeToolMsg creates a chat.Message for a tool result without appending it to the store
func makeToolMsg(tc schema.ToolCall, content string, terminating bool) *chat.Message {
	schemaMsg := &schema.Message{
		Role:       schema.Tool,
		Content:    content,
		ToolCallID: tc.ID,
		ToolName:   tc.Function.Name,
	}
	return &chat.Message{
		ID:   chat.GenerateTurnID(),
		Data: schemaMsg,
		Meta: chat.Meta{
			CreatedAt: time.Now(),
			Tool: &chat.ToolMeta{
				ToolCallID:  tc.ID,
				Terminating: terminating,
			},
		},
	}
}

// makeToolErrorMsg creates a chat.Message for a tool error without appending it to the store
func makeToolErrorMsg(tc schema.ToolCall, code, reason string) *chat.Message {
	return makeToolMsg(tc, fmt.Sprintf(`{"error":%q,"reason":%q}`, code, reason), false)
}
