package agent

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
)

// TODO: make configurable
const mainSystemPrompt = "agent"
const defaultMaxRounds = 100
const defaultTimeout = 180 * time.Second

const abortedToolErrorCode = "incomplete_previous_turn"
const abortedToolErrorReason = "tool call aborted"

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
	toolsEnabled  bool
	workspace     *workspace.Workspace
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

// RepairMetrics captures validation/repair results
type RepairMetrics struct {
	MessagesScanned int
	RepairCount     int
	Duration        time.Duration
}

// ContextMetrics captures context assembly results
type ContextMetrics struct {
	TotalMessages int
	ByRole        types.MessageCounters
	Duration      time.Duration
}

// Stream handle allowing consumers to range over events and wait for a final summary
type Stream struct {
	cancel context.CancelFunc
	wait   func() (*Response, error) // blocks until stream completes
}

func (s *Stream) Cancel()                  { s.cancel() }
func (s *Stream) Wait() (*Response, error) { return s.wait() }

// NewAgent creates a new agent with the given dependencies.
// Accepts concrete implementations but depends on minimal interfaces internally.
func NewAgent(modelClient ModelGenerator, toolRegistry *tools.Registry,
	promptLoader *prompts.Loader, store TranscriptStore, config *Config, toolsEnabled bool, ws *workspace.Workspace) (*Agent, error) {
	slog.Debug("Creating new agent")

	if store == nil {
		return nil, fmt.Errorf("transcript store cannot be nil")
	}

	if config == nil {
		config = &Config{
			MaxRounds: defaultMaxRounds,
			Timeout:   defaultTimeout,
		}
	}

	if config.MaxRounds <= 0 {
		config.MaxRounds = defaultMaxRounds
	}
	if config.Timeout <= 0 {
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
		toolsEnabled:  toolsEnabled,
		workspace:     ws,
	}, nil
}

// ClearTranscript resets the conversation history
func (a *Agent) ClearTranscript() error {
	slog.Info("Clearing transcript")
	return a.store.Reset()
}

// StreamWithToolExecution starts a conversation turn with tool execution capabilities
// It appends the user message, validates/repairs the transcript, and begins the agent loop.
func (a *Agent) StreamWithToolExecution(ctx context.Context, userText string, auth Authorizer, pub EventPublisher) (*Stream, error) {
	// Append user message to transcript
	userEntry := chat.NewUserEntry(chat.GenerateTurnID(), userText, time.Now())
	if err := a.store.Append(userEntry); err != nil {
		return nil, fmt.Errorf("failed to append user message: %w", err)
	}

	slog.Info("User message appended to transcript", "user_msg_id", string(userEntry.ID))

	ctx, cancel := context.WithCancel(ctx)
	waitCh := make(chan struct{})

	var finalResp *Response
	var finalErr error

	go func() {
		defer close(waitCh)
		defer cancel()

		runner := newTurnRunner(a, ctx, pub, auth)
		finalResp, finalErr = runner.run()
	}()

	startTime := time.Now()
	return &Stream{
		cancel: cancel,
		wait: func() (*Response, error) {
			slog.Debug("Waiting for conclusion of agent loop")
			<-waitCh
			duration := time.Since(startTime)
			slog.Debug("Agent loop concluded", "duration.ms", int(duration.Milliseconds()))
			return finalResp, finalErr
		},
	}, nil
}

// assembleContext validates/repairs transcript invariants and returns the full message context.
// This should be called before sending context to the model.
func (a *Agent) assembleContext() ([]*schema.Message, ContextMetrics, error) {
	start := time.Now()

	// Must be called _before_ assembling context
	_ = a.validateAndRepair()

	msgs, err := a.contextMessages()
	if err != nil {
		return nil, ContextMetrics{}, err
	}

	return msgs, ContextMetrics{
		TotalMessages: len(msgs),
		ByRole:        countMessagesByRole(msgs),
		Duration:      time.Since(start),
	}, nil
}

// contextMessages returns the full message context without validation/repair.
func (a *Agent) contextMessages() ([]*schema.Message, error) {
	sp, ok := a.systemPrompts[mainSystemPrompt]
	if !ok {
		return nil, fmt.Errorf("no system prompt configured for agent")
	}

	msgs := a.store.Context()

	// Inject session context as first user message (after system prompt)
	if a.workspace != nil {
		sc := NewSessionContext(a.workspace)
		sessionMsg := schema.UserMessage(sc.Render())
		msgs = append([]*schema.Message{sessionMsg}, msgs...)
	}

	// Prepend system prompt
	if sp != "" {
		msgs = append([]*schema.Message{schema.SystemMessage(sp)}, msgs...)
	}

	return msgs, nil
}

// validateAndRepair ensures transcript invariants before model calls
// Scans for assistant messages with tool_calls that lack matching tool results
// and synthesizes error tool messages for any missing tool_call_ids
func (a *Agent) validateAndRepair() RepairMetrics {
	start := time.Now()
	msgs := a.store.Context()
	toolCallsSeen := make(map[string]bool)

	// First pass: record all tool result messages
	for _, msg := range msgs {
		if msg.Role != schema.Tool {
			continue
		} else if msg.ToolCallID == "" {
			slog.Warn("Validator found tool message with missing tool call ID", "msg", msg)
			continue
		}

		toolCallsSeen[msg.ToolCallID] = true
	}

	// Second pass: find assistant messages with unmatched tool calls
	var fixups []*chat.Entry
	for i, msg := range msgs {
		if msg.Role != schema.Assistant || len(msg.ToolCalls) <= 0 {
			continue
		}

		// Check for missing tool results
		for _, tc := range msg.ToolCalls {
			if toolCallsSeen[tc.ID] {
				continue
			}

			fixup := a.makeAbortedToolEntry(tc)
			fixups = append(fixups, fixup)
			toolCallsSeen[tc.ID] = true

			slog.Warn("Validator repaired missing tool result message",
				"tool.name", fixup.Message.ToolName,
				"tool_call_id", tc.ID,
				"msg_index", i)
		}
	}

	if len(fixups) > 0 {
		if err := a.store.Append(fixups...); err != nil {
			slog.Error("Failed to append repair fixups to store", "error", err)
		}
	}

	return RepairMetrics{
		MessagesScanned: len(msgs),
		RepairCount:     len(fixups),
		Duration:        time.Since(start),
	}
}

// appendEntry appends a message entry to the store.
// This is the single persistence method. All message creation should be done via pure functions
// (makeToolEntry, makeToolErrorEntry, etc.) before calling this.
func (a *Agent) appendEntry(msg *chat.Entry) {
	if err := a.store.Append(msg); err != nil {
		slog.Error("Failed to append message", "error", err)
	}
}

// makeAbortedToolEntry synthesizes an error tool entry for a ToolCall that never produced a result.
// It prefers human tool names when available but falls back to the raw function name if binding
// fails. This is used both by validateAndRepair and by tool execution to ensure consistent
// representation of aborted tool calls.
func (a *Agent) makeAbortedToolEntry(tc schema.ToolCall) *chat.Entry {
	c, err := a.toolRegistry.Bind(tc)
	if err != nil {
		slog.Warn("Failed to bind tool call for aborted entry",
			"tool.name", tc.Function.Name,
			"tool_call_id", tc.ID,
			"error", err)
		return makeToolBindErrorEntry(tc, abortedToolErrorCode, abortedToolErrorReason)
	}

	return makeToolErrorEntry(c, abortedToolErrorCode, abortedToolErrorReason)
}

// makeToolEntry creates a chat.Entry for a tool result without appending it to the store
func makeToolEntry(c *tools.Call, content string, terminating bool) *chat.Entry {
	return makeToolEntryFromRaw(c.ID(), c.HumanName(), content, terminating)
}

// makeToolErrorEntry creates a chat.Entry for a tool error without appending it to the store
func makeToolErrorEntry(c *tools.Call, code, reason string) *chat.Entry {
	return makeToolEntry(c, fmt.Sprintf(`{"error":%q,"reason":%q}`, code, reason), false)
}

// makeToolBindErrorEntry creates a chat.Entry for a tool bind error when we don't have a valid Call object
func makeToolBindErrorEntry(tc schema.ToolCall, code, reason string) *chat.Entry {
	content := fmt.Sprintf(`{"error":%q,"reason":%q}`, code, reason)
	return makeToolEntryFromRaw(tc.ID, tc.Function.Name, content, false)
}

// makeToolEntryFromRaw creates a chat.Entry for a tool result using raw ID/name strings.
// This is the generalized version used by both makeToolMsg and makeToolBindErrorMsg.
func makeToolEntryFromRaw(toolCallID, toolName, content string, terminating bool) *chat.Entry {
	schemaMsg := &schema.Message{
		Role:       schema.Tool,
		Content:    content,
		ToolCallID: toolCallID,
		ToolName:   toolName,
	}

	meta := chat.Meta{CreatedAt: time.Now()}
	if terminating || toolCallID != "" {
		// Only add Tool metadata if terminating or we have a valid call ID
		meta.Tool = &chat.ToolMeta{
			ToolCallID:  toolCallID,
			Terminating: terminating,
		}
	}

	return &chat.Entry{
		ID:      chat.GenerateTurnID(),
		Message: schemaMsg,
		Meta:    meta,
	}
}

// countMessagesByRole returns message counts by role
func countMessagesByRole(msgs []*schema.Message) types.MessageCounters {
	var counters types.MessageCounters
	for _, msg := range msgs {
		switch msg.Role {
		case schema.User:
			counters.User++
		case schema.Assistant:
			counters.Assistant++
		case schema.Tool:
			counters.Tools++
		}
	}
	return counters
}

// resolveSystemPrompt resolves the system prompt from config
func resolveSystemPrompt(promptLoader *prompts.Loader, name string) (string, error) {
	if promptLoader == nil {
		return "", fmt.Errorf("No prompt loader given")
	}

	prompt, err := promptLoader.Get(name)
	if err != nil {
		slog.Error("Failed to load system prompt", "error", err, "name", name)
		return "", fmt.Errorf("failed to load system prompt: %w", err)
	}

	slog.Info("System prompt loaded", "name", name)
	return prompt, nil
}
