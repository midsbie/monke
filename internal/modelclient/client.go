package modelclient

import (
	"context"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const defaultTimeout = 180 * time.Second

// TokenUsage represents model token consumption
type TokenUsage struct {
	Input  int
	Cached int
	Output int
}

// ModelClient provides a simplified interface for model interaction
type ModelClient interface {
	Generate(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo) (*schema.Message, TokenUsage, error)
}

// Config for model client creation
type Config struct {
	APIKey  string
	Model   string
	Timeout time.Duration
}

// client implements ModelClient using Eino's ToolCallingChatModel
type client struct {
	chatModel model.ToolCallingChatModel
	timeout   time.Duration
}

// NewClient creates a new model client with the provided chat model
func NewClient(chatModel model.ToolCallingChatModel, timeout time.Duration) ModelClient {
	if timeout == 0 {
		timeout = 180 * time.Second
	}
	return &client{
		chatModel: chatModel,
		timeout:   timeout,
	}
}

// Generate sends a request to the model and returns the response with usage stats
func (c *client) Generate(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo) (*schema.Message, TokenUsage, error) {
	genCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var opts []model.Option
	if len(tools) > 0 {
		opts = append(opts, model.WithTools(tools))
	}

	resp, err := c.chatModel.Generate(genCtx, messages, opts...)
	if err != nil {
		return nil, TokenUsage{}, err
	}

	// Extract usage information
	usage := TokenUsage{
		Input:  resp.ResponseMeta.Usage.PromptTokens,
		Cached: resp.ResponseMeta.Usage.PromptTokenDetails.CachedTokens,
		Output: resp.ResponseMeta.Usage.CompletionTokens,
	}

	return resp, usage, nil
}
