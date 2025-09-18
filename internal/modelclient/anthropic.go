package modelclient

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/claude"
	"github.com/midsbie/monke/internal/config"
)

// NewAnthropicClient creates a new ModelClient using Anthropic's chat model.
func NewAnthropicClient(cfg *config.ProviderConfig) (ModelClient, error) {
	chatModel, err := claude.NewChatModel(context.Background(), &claude.Config{
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
		BaseURL: cfg.BaseURL,
	})
	if err != nil {
		return nil, err
	}

	return NewClient(chatModel), nil
}
