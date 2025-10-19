package modelclient

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/gemini"
	"github.com/midsbie/monke/internal/config"
	"google.golang.org/genai"
)

// NewGeminiClient creates a new ModelClient using Gemini chat model.
func NewGeminiClient(cfg *config.ProviderConfig) (ModelClient, error) {
	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey: cfg.APIKey,
	})
	if err != nil {
		return nil, err
	}

	chatModel, err := gemini.NewChatModel(context.Background(), &gemini.Config{
		Client: client,
		Model:  cfg.Model,
	})
	if err != nil {
		return nil, err
	}

	return NewClient(chatModel), nil
}
