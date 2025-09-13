package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/rs/zerolog/log"
)

// Agent orchestrates tool-calling loops and manages conversation flow
type Agent struct {
	modelClient  modelclient.ModelClient
	toolRegistry *tools.Registry
	promptLoader *prompts.Loader
	maxRounds    int
	timeout      time.Duration
}

// Config holds agent configuration
type Config struct {
	MaxRounds int
	Timeout   time.Duration
}

// TokenUsage represents cumulative token consumption
type TokenUsage struct {
	Input  int
	Cached int
	Output int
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
	Usage  TokenUsage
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
	Kind       EventKind
	At         time.Time        // event timestamp
	Message    *schema.Message  // for assistant/tool messages (raw, unwrapped)
	ToolCall   *schema.ToolCall // when Kind == EventToolCallStart
	ToolName   string           // convenience
	ToolOutput string           // when Kind == EventToolResult (truncated or full)
	Usage      TokenUsage       // cumulative; filled on updates and final
	Err        error            // when Kind == EventError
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
func NewAgent(modelClient modelclient.ModelClient, toolRegistry *tools.Registry, promptLoader *prompts.Loader, config *Config) *Agent {
	if config == nil {
		config = &Config{
			MaxRounds: 10,
			Timeout:   180 * time.Second,
		}
	}
	if config.MaxRounds <= 0 {
		config.MaxRounds = 10
	}
	if config.Timeout == 0 {
		config.Timeout = 180 * time.Second
	}

	return &Agent{
		modelClient:  modelClient,
		toolRegistry: toolRegistry,
		promptLoader: promptLoader,
		maxRounds:    config.MaxRounds,
		timeout:      config.Timeout,
	}
}

// StreamWithToolExecution starts a conversation with tool execution capabilities
func (a *Agent) StreamWithToolExecution(ctx context.Context, msgs []*schema.Message) (*Stream, error) {
	// Ensure system prompt first
	sp, err := a.resolveSystemPrompt()
	if err != nil {
		return nil, err
	}
	if sp != "" {
		msgs = append([]*schema.Message{schema.SystemMessage(sp)}, msgs...)
	}

	ch := make(chan Event, 8)
	use := TokenUsage{}
	ctx, cancel := context.WithCancel(ctx)

	waitCh := make(chan struct{})
	var finalResp *Response
	var finalErr error

	go func() {
		defer close(ch)
		defer close(waitCh)
		defer cancel()

		rounds := 0
		for rounds < a.maxRounds {
			resp, usage, err := a.modelClient.Generate(ctx, msgs, a.toolRegistry.ToolInfos())
			if err != nil {
				ch <- Event{Kind: EventError, At: time.Now(), Err: err}
				finalErr = err
				return
			}

			// Update cumulative usage
			use.Input += usage.Input
			use.Cached += usage.Cached
			use.Output += usage.Output

			// Emit assistant message
			ch <- Event{Kind: EventAssistantMessage, At: time.Now(), Message: resp}
			ch <- Event{Kind: EventUsageUpdate, At: time.Now(), Usage: use}

			msgs = append(msgs, resp)

			if !hasToolCalls(resp) {
				finalResp = &Response{Status: StatusOK, Usage: use}
				ch <- Event{Kind: EventTerminated, At: time.Now(), Usage: use}
				return
			}

			// Execute tool calls
			toolMsgs, shouldTerminate := a.executeToolCalls(ctx, resp.ToolCalls)
			for i, tc := range resp.ToolCalls {
				ch <- Event{Kind: EventToolCallStart, At: time.Now(), ToolCall: &tc, ToolName: tc.Function.Name}
				// toolMsgs[i] corresponds to tc
				tm := toolMsgs[i]
				ch <- Event{Kind: EventToolResult, At: time.Now(), Message: tm, ToolName: tc.Function.Name, ToolOutput: tm.Content}
				msgs = append(msgs, tm)
			}
			if shouldTerminate {
				finalResp = &Response{Status: StatusOK, Usage: use}
				ch <- Event{Kind: EventTerminated, At: time.Now(), Usage: use}
				return
			}
			rounds++
		}

		// Max rounds reached
		finalResp = &Response{Status: StatusToolExecutionExceeded, Usage: use}
		ch <- Event{Kind: EventTerminated, At: time.Now(), Usage: use}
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

// executeToolCalls processes tool calls from a message and returns the results
func (a *Agent) executeToolCalls(ctx context.Context, toolCalls []schema.ToolCall) ([]*schema.Message, bool) {
	if len(toolCalls) == 0 {
		return nil, false
	}

	var resultMessages []*schema.Message
	shouldTerminate := false

	for _, toolCall := range toolCalls {
		result := a.toolRegistry.ExecuteToolCall(ctx, toolCall)

		var resultMessage *schema.Message
		if result.Error != nil {
			// Create an error response message
			errorText := fmt.Sprintf("Tool execution error: %v", result.Error)
			resultMessage = &schema.Message{
				Role:       schema.Tool,
				Content:    errorText,
				ToolCallID: toolCall.ID,
				ToolName:   toolCall.Function.Name,
			}
			log.Error().Err(result.Error).
				Str("tool_name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Msg("Tool execution failed")
		} else {
			// Create a success response message
			resultMessage = &schema.Message{
				Role:       schema.Tool,
				Content:    result.Content,
				ToolCallID: toolCall.ID,
				ToolName:   toolCall.Function.Name,
			}
			log.Debug().
				Str("tool_name", toolCall.Function.Name).
				Str("tool_call_id", toolCall.ID).
				Bool("is_terminating", result.IsTerminating).
				Msg("Tool executed successfully")
		}

		resultMessages = append(resultMessages, resultMessage)

		// Check if this tool result should terminate the reasoning chain
		if result.IsTerminating {
			shouldTerminate = true
		}
	}

	return resultMessages, shouldTerminate
}

// resolveSystemPrompt resolves the system prompt from config
func (a *Agent) resolveSystemPrompt() (string, error) {
	if a.promptLoader == nil {
		return "", nil
	}

	prompt, err := a.promptLoader.Get("agent")
	if err != nil {
		log.Error().Err(err).Str("name", "agent").Msg("failed to load system prompt")
		return "", fmt.Errorf("failed to load system prompt: %w", err)
	}

	return prompt, nil
}

// hasToolCalls checks if a message contains tool calls
func hasToolCalls(msg *schema.Message) bool {
	return msg != nil && len(msg.ToolCalls) > 0
}

// TextFromMessage extracts text content from a message
func TextFromMessage(msg *schema.Message) string {
	if msg == nil {
		return ""
	}

	if len(msg.MultiContent) < 1 {
		return msg.Content
	}

	var textParts []string
	for _, part := range msg.MultiContent {
		switch part.Type {
		case schema.ChatMessagePartTypeText:
			if part.Text == "" {
				log.Warn().Interface("part", part).Msg("Text part with empty text")
				continue
			}
			textParts = append(textParts, part.Text)
		default:
			log.Warn().Interface("part", part).Msg("Unsupported message part type")
		}
	}

	return strings.TrimSpace(strings.Join(textParts, " "))
}