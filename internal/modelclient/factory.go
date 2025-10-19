package modelclient

import (
	"fmt"

	"github.com/midsbie/monke/internal/config"
)

// NewClientFromConfig is a factory function that creates a ModelClient based on the provided model configuration.
func NewClientFromConfig(cfg *config.ProviderConfig) (ModelClient, error) {
	switch cfg.Provider {
	case config.ProviderAnthropic:
		return NewAnthropicClient(cfg)
	case config.ProviderArk:
		return NewArkClient(cfg)
	case config.ProviderArkBot:
		return NewArkBotClient(cfg)
	case config.ProviderDeepSeek:
		return NewDeepSeekClient(cfg)
	case config.ProviderGemini:
		return NewGeminiClient(cfg)
	case config.ProviderOllama:
		return NewOllamaClient(cfg)
	case config.ProviderOpenAI:
		return NewOpenAIClient(cfg)
	case config.ProviderQwen:
		return NewQwenClient(cfg)
	default:
		return nil, fmt.Errorf("unknown model provider: %s", cfg.Provider)
	}
}
