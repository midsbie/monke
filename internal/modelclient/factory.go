package modelclient

import (
	"fmt"

	"github.com/midsbie/monke/internal/config"
)

// NewClientFromConfig is a factory function that creates a ModelClient based on the provided model configuration.
func NewClientFromConfig(cfg *config.ProviderConfig) (ModelClient, error) {
	switch cfg.Provider {
	case config.ProviderDeepSeek:
		return NewDeepSeekClient(cfg)
	case config.ProviderOpenAI:
		return NewOpenAIClient(cfg)
	case config.ProviderAnthropic:
		return NewAnthropicClient(cfg)
	case config.ProviderOllama:
		return NewOllamaClient(cfg)
	default:
		return nil, fmt.Errorf("unknown model provider: %s", cfg.Provider)
	}
}
