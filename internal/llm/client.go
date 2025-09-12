package llm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/rs/zerolog/log"
)

const systemPrompt = "agent"
const chatModelName = "deepseek-chat"

var ErrorNoPromptLoader = fmt.Errorf("no prompt loader configured")

type Client struct {
	chatModel    model.ToolCallingChatModel
	promptLoader *prompts.Loader
	tools        []*schema.ToolInfo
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

// NewClient creates a new client with DeepSeek model
func NewClient(apiKey string, promptLoader *prompts.Loader) (*Client, error) {
	chatModel, err := deepseek.NewChatModel(context.Background(), &deepseek.ChatModelConfig{
		APIKey: apiKey,
		Model:  chatModelName,
	})
	if err != nil {
		return nil, err
	}

	tools, err := NewCodingAgentTools()
	if err != nil {
		return nil, err
	}

	return &Client{
		chatModel:    chatModel,
		promptLoader: promptLoader,
		tools:        tools,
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

	response, err := c.chatModel.Generate(genCtx, schemaMessages, model.WithTools(c.tools))
	if err != nil {
		return nil, err
	}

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

// resolveSystemPrompt resolves the system prompt from config
func (c *Client) resolveSystemPrompt() (string, error) {
	// Try to load from prompt loader
	if c.promptLoader == nil {
		return "", ErrorNoPromptLoader
	}

	if prompt, err := c.promptLoader.Get(systemPrompt); err == nil {
		return prompt, nil
	} else {
		log.Error().Err(err).Str("prompt_id", systemPrompt).Msg("failed to load system prompt")
		return "", fmt.Errorf("failed to load system prompt: %w", err)

	}
}
