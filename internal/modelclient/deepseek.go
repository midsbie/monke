package modelclient

import (
	"context"
	"time"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
)

const defaultDeepSeekModel = "deepseek-chat"

// DeepSeekConfig holds configuration for DeepSeek model client
type DeepSeekConfig struct {
	APIKey  string
	Model   string
	Timeout time.Duration
}

// NewDeepSeekClient creates a new ModelClient using DeepSeek's chat model
func NewDeepSeekClient(config DeepSeekConfig) (ModelClient, error) {
	if config.Model == "" {
		config.Model = defaultDeepSeekModel
	}
	if config.Timeout == 0 {
		config.Timeout = defaultTimeout
	}

	chatModel, err := deepseek.NewChatModel(context.Background(), &deepseek.ChatModelConfig{
		APIKey: config.APIKey,
		Model:  config.Model,
	})
	if err != nil {
		return nil, err
	}

	return NewClient(chatModel, config.Timeout), nil
}
