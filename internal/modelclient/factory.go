package modelclient

import (
	"context"
	"fmt"

	"github.com/midsbie/monke/internal/config"
)

// NewClientFromConfig is a factory function that creates a ModelClient based on the provided model configuration.
func NewClientFromConfig(ctx context.Context, cfg *config.ProviderConfig) (ModelClient, error) {
	switch cfg.Provider {
	case config.ProviderAnthropic:
		return NewAnthropicClient(ctx, cfg)
	case config.ProviderArk:
		return NewArkClient(ctx, cfg)
	case config.ProviderArkBot:
		return NewArkBotClient(ctx, cfg)
	case config.ProviderDeepSeek:
		return NewDeepSeekClient(ctx, cfg)
	case config.ProviderGemini:
		return NewGeminiClient(ctx, cfg)
	case config.ProviderOllama:
		return NewOllamaClient(ctx, cfg)
	case config.ProviderOpenAI:
		return NewOpenAIClient(ctx, cfg)
	case config.ProviderQwen:
		return NewQwenClient(ctx, cfg)
	default:
		return nil, fmt.Errorf("unknown model provider: %s", cfg.Provider)
	}
}
