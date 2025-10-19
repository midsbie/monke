package modelclient

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/arkbot"
	"github.com/midsbie/monke/internal/config"
)

// NewArkBotClient creates a new ModelClient using ArkBot chat model.
func NewArkBotClient(cfg *config.ProviderConfig) (ModelClient, error) {
	chatModel, err := arkbot.NewChatModel(context.Background(), &arkbot.Config{
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
		BaseURL: cfg.BaseURLString(),
	})
	if err != nil {
		return nil, err
	}
	return NewClient(chatModel), nil
}
