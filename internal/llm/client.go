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

type Message struct {
	Role    string
	Content string
}

type TokenUsage struct {
	Input  int
	Cached int
	Output int
}

type Response struct {
	Text  string
	Usage TokenUsage
}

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

// Generate sends a sequence of messages to the underlying chat model and returns the model's
// response. It automatically prepends a resolved system prompt (if available), applies role-based
// formatting for user/assistant/system messages, and enforces a configurable timeout. The method
// also reports token usage (input, cached, and output) in the returned Response.
func (c *Client) Generate(ctx context.Context, messages []Message, config *GenerateConfig) (*Response, error) {
	if config == nil {
		config = &GenerateConfig{
			Timeout: 180 * time.Second,
		}
	}

	schemaMessages := make([]*schema.Message, 0, len(messages)+1)

	systemPrompt, err := c.resolveSystemPrompt()
	if err != nil {
		return nil, err
	}

	if systemPrompt != "" {
		schemaMessages = append(schemaMessages, schema.SystemMessage(systemPrompt))
	}

	for _, msg := range messages {
		switch msg.Role {
		case "user":
			schemaMessages = append(schemaMessages, schema.UserMessage(msg.Content))
		case "assistant":
			schemaMessages = append(schemaMessages, schema.AssistantMessage(msg.Content, nil))
		case "system":
			schemaMessages = append(schemaMessages, schema.SystemMessage(msg.Content))
		}
	}

	genCtx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	// TODO: must set temperature with `model.WithTemperature`; for reasons why, refer to
	// Deepseek's docs at: https://api-docs.deepseek.com/quick_start/parameter_settings
	response, err := c.chatModel.Generate(genCtx, schemaMessages, model.WithTools(c.tools))
	if err != nil {
		return nil, err
	}

	log.Debug().Msg(DumpSchemaMessage(response))
	responseText := strings.TrimSpace(TextFromMessage(response))

	tokenUsage := TokenUsage{
		Input:  response.ResponseMeta.Usage.PromptTokens,
		Cached: response.ResponseMeta.Usage.PromptTokenDetails.CachedTokens,
		Output: response.ResponseMeta.Usage.CompletionTokens,
	}

	return &Response{
		Text:  responseText,
		Usage: tokenUsage,
	}, nil
}

// GenerateWithToolExecution extends Generate to automatically handle tool calls.
// It will keep executing tool calls and generating responses until either:
// 1. A tool signals termination (IsTerminating = true)
// 2. The LLM stops making tool calls
// 3. MaxToolRounds is reached (if specified)
// Returns the final response and the complete conversation history including tool executions.
func (c *Client) GenerateWithToolExecution(
	ctx context.Context, messages []Message, config *GenerateConfig, maxToolRounds int) (*Response, error) {
	if maxToolRounds <= 0 {
		maxToolRounds = 10 // Default maximum rounds to prevent infinite loops
	}

	// Convert initial messages to schema format and add system prompt
	schemaMessages := make([]*schema.Message, 0, len(messages)+1)

	systemPrompt, err := c.resolveSystemPrompt()
	if err != nil {
		return nil, err
	}

	if systemPrompt != "" {
		schemaMessages = append(schemaMessages, schema.SystemMessage(systemPrompt))
	}

	for _, msg := range messages {
		switch msg.Role {
		case "user":
			schemaMessages = append(schemaMessages, schema.UserMessage(msg.Content))
		case "assistant":
			schemaMessages = append(schemaMessages, schema.AssistantMessage(msg.Content, nil))
		case "system":
			schemaMessages = append(schemaMessages, schema.SystemMessage(msg.Content))
		}
	}

	totalUsage := TokenUsage{}
	toolRounds := 0

	for toolRounds < maxToolRounds {
		// Generate response from the LLM
		if config == nil {
			config = &GenerateConfig{Timeout: 180 * time.Second}
		}

		genCtx, cancel := context.WithTimeout(ctx, config.Timeout)
		response, err := c.chatModel.Generate(genCtx, schemaMessages, model.WithTools(c.tools))
		cancel()

		if err != nil {
			return nil, err
		}

		log.Debug().Msg(DumpSchemaMessage(response))

		// Accumulate token usage
		totalUsage.Input += response.ResponseMeta.Usage.PromptTokens
		totalUsage.Cached += response.ResponseMeta.Usage.PromptTokenDetails.CachedTokens
		totalUsage.Output += response.ResponseMeta.Usage.CompletionTokens

		// Add the assistant's response to the conversation
		schemaMessages = append(schemaMessages, response)

		// Check if the response contains tool calls
		if !c.HasToolCalls(response) {
			// No tool calls, we're done
			responseText := strings.TrimSpace(TextFromMessage(response))
			return &Response{
				Text:  responseText,
				Usage: totalUsage,
			}, nil
		}

		// Execute the tool calls
		toolResults, shouldTerminate := c.ExecuteToolCalls(ctx, response.ToolCalls)

		// Add tool results to the conversation
		schemaMessages = append(schemaMessages, toolResults...)

		// Check if any tool requested termination
		if shouldTerminate {
			// Build final response from the last assistant message
			responseText := strings.TrimSpace(TextFromMessage(response))
			return &Response{
				Text:  responseText,
				Usage: totalUsage,
			}, nil
		}

		toolRounds++
	}

	// Maximum rounds reached
	responseText := strings.TrimSpace(TextFromMessage(schemaMessages[len(schemaMessages)-1]))
	return &Response{
		Text:  responseText + "\n\n[Max tool execution rounds reached]",
		Usage: totalUsage,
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

	return strings.Join(textParts, " ")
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
