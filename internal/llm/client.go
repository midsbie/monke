package llm

import (
	"context"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const DefaultSystemPrompt = `\
You are Monke, a helpful code assistant designed to help developers with programming tasks.
You should:
- Provide clear, concise answers
- Focus on practical solutions
- Explain code when helpful
- Ask clarifying questions when needed
- Be encouraging and supportive

Keep responses focused and actionable.`

type Client struct {
	chatModel model.ToolCallingChatModel
}

type Config struct {
	SystemPrompt string
	Timeout      time.Duration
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

// NewDeepSeekClient creates a new client with DeepSeek model
func NewDeepSeekClient(apiKey string) (*Client, error) {
	chatModel, err := deepseek.NewChatModel(context.Background(), &deepseek.ChatModelConfig{
		APIKey: apiKey,
		Model:  "deepseek-chat",
	})
	if err != nil {
		return nil, err
	}

	return &Client{
		chatModel: chatModel,
	}, nil
}

func (c *Client) Generate(ctx context.Context, messages []Message, config *Config) (*Response, error) {
	if config == nil {
		config = &Config{
			SystemPrompt: DefaultSystemPrompt,
			Timeout:      30 * time.Second,
		}
	}

	// Convert our message format to eino schema
	schemaMessages := make([]*schema.Message, 0, len(messages)+1)

	// Add system prompt if provided
	if config.SystemPrompt != "" {
		schemaMessages = append(schemaMessages, schema.SystemMessage(config.SystemPrompt))
	}

	// Convert messages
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

	// Set up timeout context
	genCtx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	// Generate response
	response, err := c.chatModel.Generate(genCtx, schemaMessages, model.WithToolChoice(schema.ToolChoiceForbidden))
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

	// If MultiContent is empty, use the main Content field
	if len(msg.MultiContent) < 1 {
		return msg.Content
	}

	// Extract text from MultiContent parts
	var textParts []string
	for _, part := range msg.MultiContent {
		if part.Type == schema.ChatMessagePartTypeText && part.Text != "" {
			textParts = append(textParts, part.Text)
		}
	}

	// Join all text parts with spaces
	return strings.Join(textParts, " ")
}
