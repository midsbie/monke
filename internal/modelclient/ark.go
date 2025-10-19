package modelclient

import (
    "context"

    "github.com/cloudwego/eino-ext/components/model/ark"
    "github.com/midsbie/monke/internal/config"
)

// NewArkClient creates a new ModelClient using Ark chat model.
func NewArkClient(ctx context.Context, cfg *config.ProviderConfig) (ModelClient, error) {
    chatModel, err := ark.NewChatModel(ctx, &ark.ChatModelConfig{
        APIKey:  cfg.APIKey,
        Model:   cfg.Model,
        BaseURL: cfg.BaseURLString(),
    })
    if err != nil {
        return nil, err
    }
    return NewClient(chatModel), nil
}

