package modelclient

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/midsbie/monke/internal/config"
)

// NewOpenAIClient creates a new ModelClient using OpenAI's chat model.
func NewOpenAIClient(cfg *config.ProviderConfig) (ModelClient, error) {
	chatModel, err := openai.NewChatModel(context.Background(), &openai.ChatModelConfig{
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
		BaseURL: cfg.BaseURLString(),
	})
	if err != nil {
		return nil, err
	}

	return NewClient(chatModel), nil
}
