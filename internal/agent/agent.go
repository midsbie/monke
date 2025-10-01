package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/tools"
	"github.com/rs/zerolog/log"
)

// TODO: make configurable
const mainSystemPrompt = "agent"
const maxRounds = 100

// Agent orchestrates tool-calling loops and manages conversation flow
type Agent struct {
	modelClient   modelclient.ModelClient
	toolRegistry  *tools.Registry
	promptLoader  *prompts.Loader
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
func NewAgent(modelClient modelclient.ModelClient, toolRegistry *tools.Registry, promptLoader *prompts.Loader, config *Config) (*Agent, error) {
	log.Debug().Msg("Creating new agent")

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
		maxRounds:     config.MaxRounds,
		timeout:       config.Timeout,
		systemPrompts: sps,
	}, nil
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

// StreamWithToolExecution starts a conversation with tool execution capabilities
func (a *Agent) StreamWithToolExecution(ctx context.Context, msgs []*schema.Message) (*Stream, error) {
	sp, ok := a.systemPrompts[mainSystemPrompt]
	if !ok {
		return nil, fmt.Errorf("no system prompt configured for agent")
	} else if sp != "" {
		msgs = append([]*schema.Message{schema.SystemMessage(sp)}, msgs...)
	}

	// Sanitize transcript to ensure all tool calls have corresponding tool results
	msgs = sanitizeTranscript(msgs)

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

		round := 0
		for round <= a.maxRounds {
			round++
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

			msgs = append(msgs, resp)

			if !hasToolCalls(resp) {
				finalResp = &Response{Status: StatusOK, Usage: use}
				ch <- evTerminated(round, use, StatusOK)
				return
			}

			// Execute tool calls with authorization
			toolMsgs, shouldTerminate := a.executeToolCallsWithAuth(ctx, ch, round, resp.ToolCalls)
			msgs = append(msgs, toolMsgs...)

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
func (a *Agent) executeToolCallsWithAuth(
	ctx context.Context, eventCh chan<- Event, round int, toolCalls []schema.ToolCall) ([]*schema.Message, bool) {
	log.Debug().Int("tool.calls", len(toolCalls)).Msg("Processing tool calls with authorization")

	if len(toolCalls) == 0 {
		return nil, false
	}

	var resultMessages []*schema.Message
	shouldTerminate := false

	for _, toolCall := range toolCalls {
		tp, args, err := a.toolRegistry.PrepareToolCall(toolCall)
		if err != nil {
			dumpToolCall(&toolCall, err, "Failed to prepare tool call")

			// Synthesize error tool message to maintain transcript invariant
			msg := toolErrorMessage(toolCall, "prep_error", err.Error())
			resultMessages = append(resultMessages, msg)

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Err(err).
				Msg("Synthesized tool error message for preparation failure")

			select {
			case eventCh <- evToolResult(round, toolCall.Function.Name, msg, msg.Content):
			case <-ctx.Done():
				return resultMessages, shouldTerminate
			}

			shouldTerminate = true
			continue
		}

		dumpToolCall(&toolCall, "Prepared tool call")

		// Request authorization for this tool call
		authCh := make(chan AuthorizationResult, 1)

		// Send authorization request event
		select {
		case eventCh <- evToolCallStart(round, toolCall.Function.Name, tp, args, authCh):
		case <-ctx.Done():
			return resultMessages, shouldTerminate
		}

		log.Debug().
			Str("tool.name", toolCall.Function.Name).
			Msg("Requesting tool authorization")

		// Wait for authorization result
		var authResult AuthorizationResult
		select {
		case authResult = <-authCh:
		case <-ctx.Done():
			return resultMessages, shouldTerminate
		}

		switch authResult.Status {
		case ToolAuthApproved, ToolAuthInternalApproved:
			// Execute the authorized tool
			log.Debug().
				Str("tool.name", toolCall.Function.Name).
				Msg("Executing authorized tool")
			result := a.toolRegistry.ExecuteToolCall(ctx, toolCall)

			var resultMessage *schema.Message
			if result.Error == nil {
				resultMessage = &schema.Message{
					Role:       schema.Tool,
					Content:    result.Content,
					ToolCallID: toolCall.ID,
					ToolName:   toolCall.Function.Name,
				}
				log.Debug().
					Str("tool.name", toolCall.Function.Name).
					Int("content.chars", len(result.Content)).
					Msg("Tool executed successfully")
			} else {
				content := fmt.Sprintf("Tool execution error:\n%s", result.Content)
				resultMessage = &schema.Message{
					Role:       schema.Tool,
					Content:    content,
					ToolCallID: toolCall.ID,
					ToolName:   toolCall.Function.Name,
				}
				log.Error().
					Err(result.Error).
					Str("tool.name", toolCall.Function.Name).
					Msg("Tool execution failed")
				shouldTerminate = true
			}

			resultMessages = append(resultMessages, resultMessage)
			log.Debug().Str("tool.name", toolCall.Function.Name).
				Int("content.chars", len(resultMessage.Content)).
				Msg("Tool result appended to transcript")

			select {
			case eventCh <- evToolResult(round, toolCall.Function.Name, resultMessage, resultMessage.Content):
			case <-ctx.Done():
				return resultMessages, shouldTerminate
			}

			// Check if this tool result should terminate the reasoning chain
			if result.IsTerminating {
				log.Debug().
					Str("tool.name", toolCall.Function.Name).
					Msg("Tool result indicates termination of reasoning chain")
				shouldTerminate = true
			}

		case ToolAuthDeniedByUser:
			msg := toolErrorMessage(toolCall, "denied_by_user", authResult.Reason)
			resultMessages = append(resultMessages, msg)

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Str("reason", authResult.Reason).
				Msg("Synthesized tool error message for user denial")

			select {
			case eventCh <- evToolResult(round, toolCall.Function.Name, msg, msg.Content):
			case <-ctx.Done():
				return resultMessages, shouldTerminate
			}

			shouldTerminate = true

		case ToolAuthDeniedPrepError:
			msg := toolErrorMessage(toolCall, "input_error", authResult.Reason)
			resultMessages = append(resultMessages, msg)

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Str("reason", authResult.Reason).
				Err(authResult.Err).
				Msg("Synthesized tool error message for input error")

			select {
			case eventCh <- evToolResult(round, toolCall.Function.Name, msg, msg.Content):
			case <-ctx.Done():
				return resultMessages, shouldTerminate
			}

			shouldTerminate = true

		default:
			msg := toolErrorMessage(toolCall, "denied_unknown_status", "unknown tool authorization status")
			resultMessages = append(resultMessages, msg)

			log.Info().
				Str("tool.name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Int("round", round).
				Int("status", int(authResult.Status)).
				Msg("Synthesized tool error message for unknown status")

			select {
			case eventCh <- evToolResult(round, toolCall.Function.Name, msg, msg.Content):
			case <-ctx.Done():
				return resultMessages, shouldTerminate
			}

			shouldTerminate = true
		}
	}

	return resultMessages, shouldTerminate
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

func evToolCallStart(round int, name string, tp tools.ToolProvider, args *tools.Args, authCh chan<- AuthorizationResult) Event {
	return Event{Kind: EventToolCallStart, At: time.Now(), Round: round, ToolName: name, ToolProvider: tp, ToolArgs: args, AuthorizeCh: authCh}
}

func evToolResult(round int, name string, message *schema.Message, output string) Event {
	return Event{Kind: EventToolResult, At: time.Now(), Round: round, Message: message, ToolName: name, ToolOutput: output}
}
