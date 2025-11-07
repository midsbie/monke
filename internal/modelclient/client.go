package modelclient

import (
	"context"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
	"log/slog"
)

const defaultTimeout = 180 * time.Second

// ModelClient provides a simplified interface for model interaction.
// This interface is kept for internal factory use within this package.
// Consumers (like agent) define their own minimal interfaces instead.
type ModelClient interface {
	Generate(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo) (*schema.Message, types.TokenUsage, error)
}

// client implements ModelClient using Eino's ToolCallingChatModel
var _ ModelClient = (*client)(nil)

type client struct {
	chatModel model.ToolCallingChatModel
	timeout   time.Duration
}

// NewClient creates a new model client with the provided chat model
func NewClient(chatModel model.ToolCallingChatModel) *client {
	return &client{
		chatModel: chatModel,
		// TODO: make this configurable
		timeout: defaultTimeout,
	}
}

// Generate sends a request to the model and returns the response with usage stats
func (c *client) Generate(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo) (*schema.Message, types.TokenUsage, error) {
	genCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var opts []model.Option
	if len(tools) > 0 {
		opts = append(opts, model.WithTools(tools), model.WithToolChoice(schema.ToolChoiceAllowed))
	}

	resp, err := c.chatModel.Generate(genCtx, messages, opts...)
	if err != nil {
		return nil, types.TokenUsage{}, err
	}

	// Extract usage information
	usage := types.TokenUsage{
		Input:  resp.ResponseMeta.Usage.PromptTokens,
		Cached: resp.ResponseMeta.Usage.PromptTokenDetails.CachedTokens,
		Output: resp.ResponseMeta.Usage.CompletionTokens,
	}

	return resp, usage, nil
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
				slog.Warn("Text part with empty text", "part", part)
				continue
			}
			textParts = append(textParts, part.Text)
		default:
			slog.Warn("Unsupported message part type", "part", part)
		}
	}

	return strings.TrimSpace(strings.Join(textParts, " "))
}
