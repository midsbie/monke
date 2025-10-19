package modelclient

import (
    "context"

    "github.com/cloudwego/eino-ext/components/model/qwen"
    "github.com/midsbie/monke/internal/config"
)

// NewQwenClient creates a new ModelClient using Qwen chat model.
func NewQwenClient(cfg *config.ProviderConfig) (ModelClient, error) {
    chatModel, err := qwen.NewChatModel(context.Background(), &qwen.ChatModelConfig{
        APIKey:  cfg.APIKey,
        Model:   cfg.Model,
        BaseURL: cfg.BaseURLString(),
    })
    if err != nil {
        return nil, err
    }
    return NewClient(chatModel), nil
}

