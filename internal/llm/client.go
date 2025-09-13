package llm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/llm/tools"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/rs/zerolog/log"
)

const systemPrompt = "agent"
const chatModelName = "deepseek-chat"

var ErrorNoPromptLoader = fmt.Errorf("no prompt loader configured")

type Client struct {
	chatModel    model.ToolCallingChatModel
	promptLoader *prompts.Loader
	tools        []*schema.ToolInfo
	toolRegistry *tools.Registry
	ws           *workspace.Workspace
}

type GenerateConfig struct {
	Timeout time.Duration
}

type TokenUsage struct {
	Input  int
	Cached int
	Output int
}

type Status int

const (
	StatusOK Status = iota
	StatusToolExecutionExceeded
)

type Response struct {
	Status Status
	Usage  TokenUsage
}

// EventKind enumerates all stream events.
type EventKind int

const (
	EventAssistantMessage EventKind = iota // full assistant turn from the model
	EventToolCallStart                     // about to execute a tool call
	EventToolResult                        // tool result available
	EventUsageUpdate                       // cumulative token usage update
	EventTerminated                        // reasoning chain terminated normally
	EventError                             // an error occurred; stream may end
)

// Event is the unit emitted over the stream.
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

// Stream handle allowing consumers to range over events and wait for a final summary.
type Stream struct {
	C      <-chan Event
	cancel context.CancelFunc
	wait   func() (*Response, error) // blocks until stream completes
}

func (s *Stream) Cancel()                  { s.cancel() }
func (s *Stream) Wait() (*Response, error) { return s.wait() }

// NewClient creates a new client with DeepSeek model and the given workspace sandbox.
func NewClient(apiKey string, promptLoader *prompts.Loader, ws *workspace.Workspace) (*Client, error) {
	chatModel, err := deepseek.NewChatModel(context.Background(), &deepseek.ChatModelConfig{
		APIKey: apiKey,
		Model:  chatModelName,
	})
	if err != nil {
		return nil, err
	}

	toolRegistry, err := NewToolRegistry(ws)
	if err != nil {
		return nil, err
	}

	return &Client{
		chatModel:    chatModel,
		promptLoader: promptLoader,
		tools:        toolRegistry.ToolInfos(),
		toolRegistry: toolRegistry,
		ws:           ws,
	}, nil
}

func (c *Client) StreamWithToolExecution(ctx context.Context, msgs []*schema.Message, cfg *GenerateConfig, maxRounds int) (*Stream, error) {
	if cfg == nil {
		cfg = &GenerateConfig{Timeout: 180 * time.Second}
	}
	if maxRounds <= 0 {
		maxRounds = 10
	}

	// Ensure system prompt first.
	sp, err := c.resolveSystemPrompt()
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
		for rounds < maxRounds {
			genCtx, genCancel := context.WithTimeout(ctx, cfg.Timeout)
			resp, err := c.chatModel.Generate(genCtx, msgs, model.WithTools(c.tools))
			genCancel()
			if err != nil {
				ch <- Event{Kind: EventError, At: time.Now(), Err: err}
				finalErr = err
				return
			}

			// usage
			u := resp.ResponseMeta.Usage
			use.Input += u.PromptTokens
			use.Cached += u.PromptTokenDetails.CachedTokens
			use.Output += u.CompletionTokens

			// emit assistant message
			ch <- Event{Kind: EventAssistantMessage, At: time.Now(), Message: resp}
			ch <- Event{Kind: EventUsageUpdate, At: time.Now(), Usage: use}

			msgs = append(msgs, resp)

			if !c.HasToolCalls(resp) {
				finalResp = &Response{Status: StatusOK, Usage: use}
				ch <- Event{Kind: EventTerminated, At: time.Now(), Usage: use}
				return
			}

			// execute tool calls
			toolMsgs, shouldTerminate := c.ExecuteToolCalls(ctx, resp.ToolCalls)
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

		// max rounds reached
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

// ExecuteToolCalls processes tool calls from a message and returns the results.
// It returns a slice of tool result messages and a boolean indicating if any tool
// requested termination of the reasoning chain.
func (c *Client) ExecuteToolCalls(ctx context.Context, toolCalls []schema.ToolCall) ([]*schema.Message, bool) {
	if len(toolCalls) == 0 {
		return nil, false
	}

	var resultMessages []*schema.Message
	shouldTerminate := false

	for _, toolCall := range toolCalls {
		result := c.toolRegistry.ExecuteToolCall(ctx, toolCall)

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

// HasToolCalls checks if a message contains tool calls
func (c *Client) HasToolCalls(msg *schema.Message) bool {
	return msg != nil && len(msg.ToolCalls) > 0
}

// resolveSystemPrompt resolves the system prompt from config
func (c *Client) resolveSystemPrompt() (string, error) {
	return c.resolvePrompt(systemPrompt)
}

// resolvePrompt resolves a prompt from config
func (c *Client) resolvePrompt(name string) (string, error) {
	// Try to load from prompt loader
	if c.promptLoader == nil {
		return "", ErrorNoPromptLoader
	}

	if prompt, err := c.promptLoader.Get(name); err == nil {
		return prompt, nil
	} else {
		log.Error().Err(err).Str("name", name).Msg("failed to load prompt")
		return "", fmt.Errorf("failed to load prompt: %w", err)

	}
}
