package modelclient

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/midsbie/monke/internal/config"
)

// NewDeepSeekClient creates a new ModelClient using DeepSeek's chat model.
func NewDeepSeekClient(ctx context.Context, cfg *config.ProviderConfig) (ModelClient, error) {
	chatModel, err := deepseek.NewChatModel(ctx, &deepseek.ChatModelConfig{
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
		BaseURL: cfg.BaseURLString(),
	})
	if err != nil {
		return nil, err
	}

	return NewClient(chatModel), nil
}
