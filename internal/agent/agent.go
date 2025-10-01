package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/tools"
	"github.com/rs/zerolog/log"
)

// TODO: make configurable
const mainSystemPrompt = "agent"
const maxRounds = 100

// Agent orchestrates tool-calling loops and manages conversation flow
// It is the single source of truth for conversation state
type Agent struct {
	modelClient   modelclient.ModelClient
	toolRegistry  *tools.Registry
	promptLoader  *prompts.Loader
	store         chat.TranscriptStore
	maxRounds     int
	timeout       time.Duration
	systemPrompts map[string]string
}

// Config holds agent configuration
type Config struct {
	MaxRounds int
	Timeout   time.Duration
}

// Status represents the final status of a conversation
type Status int

const (
	StatusOK Status = iota
	StatusToolExecutionExceeded
)

// Response contains the final result of a conversation
type Response struct {
	Status Status
	Usage  modelclient.TokenUsage
}

// EventKind enumerates all stream events
type EventKind int

const (
	EventAssistantMessage EventKind = iota // full assistant turn from the model
	EventToolCallStart                     // about to execute a tool call
	EventToolResult                        // tool result available
	EventUsageUpdate                       // cumulative token usage update
	EventTerminated                        // reasoning chain terminated normally
	EventError                             // an error occurred; stream may end
)

// Event is the unit emitted over the stream
type Event struct {
	Kind         EventKind
	At           time.Time       // event timestamp
	Round        int             // current round (1-based); 0 if not applicable
	Message      *schema.Message // for assistant/tool messages (raw, unwrapped)
	ToolName     string
	ToolProvider tools.ToolProvider         // when Kind == EventToolCallStart
	ToolArgs     *tools.Args                // when Kind == EventToolCallStart
	ToolOutput   string                     // when Kind == EventToolResult (truncated or full)
	Usage        modelclient.TokenUsage     // cumulative; filled on updates and final
	Err          error                      // when Kind == EventError
	AuthorizeCh  chan<- AuthorizationResult // channel to send authorization result on EventToolCallStart
	Status       Status                     // when Kind == EventTerminated
}

// Stream handle allowing consumers to range over events and wait for a final summary
type Stream struct {
	C      <-chan Event
	cancel context.CancelFunc
	wait   func() (*Response, error) // blocks until stream completes
}

func (s *Stream) Cancel()                  { s.cancel() }
func (s *Stream) Wait() (*Response, error) { return s.wait() }

// NewAgent creates a new agent with the given dependencies
func NewAgent(modelClient modelclient.ModelClient, toolRegistry *tools.Registry,
	promptLoader *prompts.Loader, store chat.TranscriptStore, config *Config) (*Agent, error) {
	log.Debug().Msg("Creating new agent")

	if store == nil {
		return nil, fmt.Errorf("transcript store cannot be nil")
	}

	if config == nil {
		config = &Config{
			MaxRounds: maxRounds,
			Timeout:   180 * time.Second,
		}
	}
	if config.MaxRounds <= 0 {
		config.MaxRounds = maxRounds
	}
	if config.Timeout == 0 {
		config.Timeout = 180 * time.Second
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
			schemaMsg := toolErrorMessage(tc, "incomplete_previous_turn", "tool call aborted")
			fixup := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: schemaMsg,
				Meta: chat.Meta{
					CreatedAt: time.Now(),
					Tool: &chat.ToolMeta{
						ToolCallID:  tc.ID,
						Terminating: false,
					},
				},
			}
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

// sanitizeTranscript ensures all assistant messages with tool_calls have corresponding tool result messages
func sanitizeTranscript(msgs []*schema.Message) []*schema.Message {
	// Track which tool call IDs we've seen tool results for
	toolCallsSeen := make(map[string]bool)

	// First pass: record all tool result messages
	for _, msg := range msgs {
		if msg.Role == schema.Tool && msg.ToolCallID != "" {
			toolCallsSeen[msg.ToolCallID] = true
		}
	}

	// Second pass: find assistant messages with unmatched tool calls
	var fixups []*schema.Message
	for i, msg := range msgs {
		if msg.Role != schema.Assistant || len(msg.ToolCalls) <= 0 {
			continue
		}

		// Check if the next messages contain all required tool results
		for _, tc := range msg.ToolCalls {
			if toolCallsSeen[tc.ID] {
				continue
			}

			// Missing tool result - synthesize an error message
			fixup := toolErrorMessage(tc, "incomplete_previous_turn", "tool call aborted")
			fixups = append(fixups, fixup)
			toolCallsSeen[tc.ID] = true

			log.Warn().
				Str("tool.name", tc.Function.Name).
				Str("tool_call_id", tc.ID).
				Int("msg_index", i).
				Msg("Sanitizer added missing tool result message")
		}
	}

	if len(fixups) > 0 {
		msgs = append(msgs, fixups...)
	}

	return msgs
}

// StreamWithToolExecution starts a conversation turn with tool execution capabilities
// It appends the user message, validates/repairs the transcript, and begins the agent loop
func (a *Agent) StreamWithToolExecution(ctx context.Context, userText string, auth Authorizer) (*Stream, error) {
	// Append user message to transcript
	userMsg := chat.NewUserMessage(chat.GenerateTurnID(), userText, time.Now())
	if err := a.store.Append(userMsg); err != nil {
		return nil, fmt.Errorf("failed to append user message: %w", err)
	}

	log.Info().Str("user_msg_id", string(userMsg.ID)).Msg("User message appended to transcript")

	// Validate and repair transcript to ensure invariants
	a.validateAndRepair()

	// Build message context with system prompt
	sp, ok := a.systemPrompts[mainSystemPrompt]
	if !ok {
		return nil, fmt.Errorf("no system prompt configured for agent")
	}

	msgs := a.store.Context()
	if sp != "" {
		msgs = append([]*schema.Message{schema.SystemMessage(sp)}, msgs...)
	}

	ch := make(chan Event, 8)
	use := modelclient.TokenUsage{}
	ctx, cancel := context.WithCancel(ctx)

	waitCh := make(chan struct{})
	var finalResp *Response
	var finalErr error

	go func() {
		defer close(ch)
		defer close(waitCh)
		defer cancel()

		round := 1
		for ; round <= a.maxRounds; round++ {
			dumpMessages(round, msgs)

			roundCtx, roundCancel := context.WithTimeout(ctx, a.timeout)
			resp, usage, err := a.modelClient.Generate(roundCtx, msgs, a.toolRegistry.ToolInfos())
			roundCancel()

			if err != nil {
				ch <- evError(round, err)
				finalErr = err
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
				Msg("Model response received")

			// Emit assistant message with current round usage
			ch <- evAssistantMessage(round, resp, usage)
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
				log.Error().Err(appendErr).Msg("Failed to append assistant message")
				ch <- evError(round, appendErr)
				finalErr = appendErr
				return
			}

			// Refresh message context from store
			msgs = a.store.Context()
			if sp != "" {
				msgs = append([]*schema.Message{schema.SystemMessage(sp)}, msgs...)
			}

			if !hasToolCalls(resp) {
				finalResp = &Response{Status: StatusOK, Usage: use}
				ch <- evTerminated(round, use, StatusOK)
				return
			}

			// Execute tool calls with authorization
			shouldTerminate := a.executeToolCallsWithAuth(ctx, ch, round, resp.ToolCalls, auth)

			if shouldTerminate {
				finalResp = &Response{Status: StatusOK, Usage: use}
				ch <- evTerminated(round, use, StatusOK)
				return
			}
		}

		// Max rounds reached
		finalResp = &Response{Status: StatusToolExecutionExceeded, Usage: use}
		ch <- evTerminated(round, use, StatusToolExecutionExceeded)
	}()

	return &Stream{
		C:      ch,
		cancel: cancel,
		wait: func() (*Response, error) {
			<-waitCh
			return finalResp, finalErr
		},
	}, nil
}

// executeToolCallsWithAuth processes tool calls with authorization from the client
// Returns whether the reasoning chain should terminate
func (a *Agent) executeToolCallsWithAuth(
	ctx context.Context, eventCh chan<- Event, round int, toolCalls []schema.ToolCall, auth Authorizer) bool {
	log.Debug().Int("tool.calls", len(toolCalls)).Msg("Processing tool calls with authorization")

	if len(toolCalls) == 0 {
		return false
	}

	shouldTerminate := false

	for _, toolCall := range toolCalls {
		tp, args, err := a.toolRegistry.PrepareToolCall(toolCall)
		if err != nil {
			dumpToolCall(&toolCall, err, "Failed to prepare tool call")

			// Synthesize error tool message to maintain transcript invariant
			schemaMsg := toolErrorMessage(toolCall, "prep_error", err.Error())
			toolMsg := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: schemaMsg,
				Meta: chat.Meta{
					CreatedAt: time.Now(),
					Tool: &chat.ToolMeta{
						ToolCallID:  toolCall.ID,
						Terminating: false,
					},
				},
			}

			if appendErr := a.store.Append(toolMsg); appendErr != nil {
				log.Error().Err(appendErr).Msg("Failed to append prep error tool message")
			}

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Err(err).
				Msg("Synthesized tool error message for preparation failure")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.Function.Name, schemaMsg, schemaMsg.Content)) {
				return shouldTerminate
			}

			shouldTerminate = true
			continue
		}

		dumpToolCall(&toolCall, "Prepared tool call")

		// Request authorization using the Authorizer interface
		preview, err := tp.Preview(ctx, args)
		if err != nil {
			log.Warn().Err(err).Str("tool.name", toolCall.Function.Name).Msg("Preview generation failed")
			preview = fmt.Sprintf("Preview unavailable: %v", err)
		}

		authResult, err := auth.Authorize(ctx, tp.HumanName(), preview, tp.IsInternal())
		if err != nil {
			log.Error().Err(err).Str("tool.name", toolCall.Function.Name).Msg("Authorization failed")

			schemaMsg := toolErrorMessage(toolCall, "auth_error", err.Error())
			toolMsg := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: schemaMsg,
				Meta: chat.Meta{
					CreatedAt: time.Now(),
					Tool: &chat.ToolMeta{
						ToolCallID:  toolCall.ID,
						Terminating: false,
					},
				},
			}

			if appendErr := a.store.Append(toolMsg); appendErr != nil {
				log.Error().Err(appendErr).Msg("Failed to append auth error tool message")
			}

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.Function.Name, schemaMsg, schemaMsg.Content)) {
				return shouldTerminate
			}

			shouldTerminate = true
			continue
		}

		switch authResult.Status {
		case ToolAuthApproved, ToolAuthInternalApproved:
			if sendEvent(ctx, eventCh, evToolCallStart(round, toolCall.Function.Name, preview)) {
				return shouldTerminate
			}

			// Execute the authorized tool
			log.Debug().
				Str("tool.name", toolCall.Function.Name).
				Msg("Executing authorized tool")
			result := a.toolRegistry.ExecuteToolCall(ctx, toolCall)

			var schemaMsg *schema.Message
			var toolMsg *chat.Message

			if result.Error == nil {
				schemaMsg = &schema.Message{
					Role:       schema.Tool,
					Content:    result.Content,
					ToolCallID: toolCall.ID,
					ToolName:   toolCall.Function.Name,
				}
				toolMsg = &chat.Message{
					ID:   chat.GenerateTurnID(),
					Data: schemaMsg,
					Meta: chat.Meta{
						CreatedAt: time.Now(),
						Tool: &chat.ToolMeta{
							ToolCallID:  toolCall.ID,
							Terminating: result.IsTerminating,
						},
					},
				}
				log.Debug().
					Str("tool.name", toolCall.Function.Name).
					Int("content.chars", len(result.Content)).
					Msg("Tool executed successfully")
			} else {
				content := fmt.Sprintf("Tool execution error:\n%s", result.Content)
				schemaMsg = &schema.Message{
					Role:       schema.Tool,
					Content:    content,
					ToolCallID: toolCall.ID,
					ToolName:   toolCall.Function.Name,
				}
				toolMsg = &chat.Message{
					ID:   chat.GenerateTurnID(),
					Data: schemaMsg,
					Meta: chat.Meta{
						CreatedAt: time.Now(),
						Tool: &chat.ToolMeta{
							ToolCallID:  toolCall.ID,
							Terminating: false,
						},
					},
				}
				log.Error().
					Err(result.Error).
					Str("tool.name", toolCall.Function.Name).
					Msg("Tool execution failed")
				shouldTerminate = true
			}

			if appendErr := a.store.Append(toolMsg); appendErr != nil {
				log.Error().Err(appendErr).Msg("Failed to append tool result message")
			}

			log.Debug().Str("tool.name", toolCall.Function.Name).
				Int("content.chars", len(schemaMsg.Content)).
				Msg("Tool result appended to transcript")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.Function.Name, schemaMsg, schemaMsg.Content)) {
				return shouldTerminate
			}

			// Check if this tool result should terminate the reasoning chain
			if result.IsTerminating {
				log.Debug().
					Str("tool.name", toolCall.Function.Name).
					Msg("Tool result indicates termination of reasoning chain")
				shouldTerminate = true
			}

		case ToolAuthDeniedByUser:
			schemaMsg := toolErrorMessage(toolCall, "denied_by_user", authResult.Reason)
			toolMsg := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: schemaMsg,
				Meta: chat.Meta{
					CreatedAt: time.Now(),
					Tool: &chat.ToolMeta{
						ToolCallID:  toolCall.ID,
						Terminating: false,
					},
				},
			}

			if appendErr := a.store.Append(toolMsg); appendErr != nil {
				log.Error().Err(appendErr).Msg("Failed to append denied tool message")
			}

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Str("reason", authResult.Reason).
				Msg("Synthesized tool error message for user denial")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.Function.Name, schemaMsg, schemaMsg.Content)) {
				return shouldTerminate
			}

			shouldTerminate = true

		case ToolAuthDeniedPrepError:
			schemaMsg := toolErrorMessage(toolCall, "input_error", authResult.Reason)
			toolMsg := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: schemaMsg,
				Meta: chat.Meta{
					CreatedAt: time.Now(),
					Tool: &chat.ToolMeta{
						ToolCallID:  toolCall.ID,
						Terminating: false,
					},
				},
			}

			if appendErr := a.store.Append(toolMsg); appendErr != nil {
				log.Error().Err(appendErr).Msg("Failed to append prep error tool message")
			}

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Str("reason", authResult.Reason).
				Err(authResult.Err).
				Msg("Synthesized tool error message for input error")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.Function.Name, schemaMsg, schemaMsg.Content)) {
				return shouldTerminate
			}

			shouldTerminate = true

		default:
			schemaMsg := toolErrorMessage(toolCall, "denied_unknown_status", "unknown tool authorization status")
			toolMsg := &chat.Message{
				ID:   chat.GenerateTurnID(),
				Data: schemaMsg,
				Meta: chat.Meta{
					CreatedAt: time.Now(),
					Tool: &chat.ToolMeta{
						ToolCallID:  toolCall.ID,
						Terminating: false,
					},
				},
			}

			if appendErr := a.store.Append(toolMsg); appendErr != nil {
				log.Error().Err(appendErr).Msg("Failed to append unknown status tool message")
			}

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Int("status", int(authResult.Status)).
				Msg("Synthesized tool error message for unknown status")

			if sendEvent(ctx, eventCh, evToolResult(round, toolCall.Function.Name, schemaMsg, schemaMsg.Content)) {
				return shouldTerminate
			}

			shouldTerminate = true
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

// sendEvent returns true if the context is done (caller should abort), false otherwise
func sendEvent(ctx context.Context, ch chan<- Event, ev Event) bool {
	select {
	case ch <- ev:
		return false
	case <-ctx.Done():
		return true
	}
}

// toolErrorMessage creates a synthetic tool result message for denied/failed tool calls
func toolErrorMessage(tc schema.ToolCall, code, reason string) *schema.Message {
	return &schema.Message{
		Role:       schema.Tool,
		ToolCallID: tc.ID,
		ToolName:   tc.Function.Name,
		Content:    fmt.Sprintf(`{"error":%q,"reason":%q}`, code, reason),
	}
}

// Standardized event constructors to ensure At and Round are always set
func evAssistantMessage(round int, msg *schema.Message, usage modelclient.TokenUsage) Event {
	return Event{Kind: EventAssistantMessage, At: time.Now(), Round: round, Message: msg, Usage: usage}
}

func evUsageUpdate(round int, usage modelclient.TokenUsage) Event {
	return Event{Kind: EventUsageUpdate, At: time.Now(), Round: round, Usage: usage}
}

func evTerminated(round int, usage modelclient.TokenUsage, status Status) Event {
	return Event{Kind: EventTerminated, At: time.Now(), Round: round, Usage: usage, Status: status}
}

func evError(round int, err error) Event {
	return Event{Kind: EventError, At: time.Now(), Round: round, Err: err}
}

func evToolCallStart(round int, name string, preview string) Event {
	return Event{Kind: EventToolCallStart, At: time.Now(), Round: round, ToolName: name, ToolOutput: preview}
}

func evToolResult(round int, name string, message *schema.Message, output string) Event {
	return Event{Kind: EventToolResult, At: time.Now(), Round: round, Message: message, ToolName: name, ToolOutput: output}
}
