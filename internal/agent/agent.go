package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/types"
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
	ctx, cancel := context.WithCancel(ctx)

	waitCh := make(chan struct{})
	var finalResp *Response

	go func() {
		defer close(ch)
		defer close(waitCh)
		defer cancel()

		runner := newTurnRunner(a, ctx, ch, auth)
		finalResp = runner.run()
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
			return finalResp, nil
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
