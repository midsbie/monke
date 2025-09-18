package modelclient

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/ollama"
	"github.com/midsbie/monke/internal/config"
)

// NewOllamaClient creates a new ModelClient using Ollama's chat model.
func NewOllamaClient(cfg *config.ProviderConfig) (ModelClient, error) {
	chatModel, err := ollama.NewChatModel(context.Background(), &ollama.ChatModelConfig{
		Model:   cfg.Model,
		BaseURL: cfg.BaseURLString(),
	})
	if err != nil {
		return nil, err
	}

	return NewClient(chatModel), nil
}
