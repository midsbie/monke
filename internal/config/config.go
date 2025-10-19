package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Provider types reused by model client factories
type ModelProvider string

const (
	ProviderArk       ModelProvider = "ark"
	ProviderArkBot    ModelProvider = "arkbot"
	ProviderAnthropic ModelProvider = "anthropic"
	ProviderDeepSeek  ModelProvider = "deepseek"
	ProviderGemini    ModelProvider = "gemini"
	ProviderOllama    ModelProvider = "ollama"
	ProviderOpenAI    ModelProvider = "openai"
	ProviderQwen      ModelProvider = "qwen"
)

type Config struct {
	DefaultProvider string           `yaml:"default_provider"`
	Providers       []ProviderConfig `yaml:"providers"`
	// Extend: timeouts, retries, rate limits, headers, org IDs, tracing, etc.
	// Example:
	// HTTPTimeoutSeconds int `yaml:"http_timeout_seconds"`
}

type ProviderConfig struct {
	Provider ModelProvider `yaml:"provider"`
	APIKey   string        `yaml:"api_key"`
	BaseURL  *string       `yaml:"base_url"`
	Model    string        `yaml:"model"`
	// Extend: Models []string `yaml:"models"`
	// Extend: Headers map[string]string `yaml:"headers"`
}

func (c *ProviderConfig) BaseURLString() string {
	if c.BaseURL != nil {
		return *c.BaseURL
	}
	return ""
}

type loaded struct {
	cfg        *Config
	byProvider map[ModelProvider]*ProviderConfig
}

func LoadConfig(path string) (*loaded, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	// Expand envs conservatively: allow ${VAR} but keep unknowns intact.
	expanded := os.Expand(string(data), func(key string) string {
		if key == "" {
			return ""
		}
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		// Leave as-is if not set (prevents surprising collapses)
		return "${" + key + "}"
	})

	dec := yaml.NewDecoder(strings.NewReader(expanded))
	dec.KnownFields(true)

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse YAML %q: %w", path, err)
	}

	if err := validateConfig(&cfg); err != nil {
		return nil, err
	}

	index := make(map[ModelProvider]*ProviderConfig, len(cfg.Providers))
	for i := range cfg.Providers {
		p := &cfg.Providers[i]
		if _, dup := index[p.Provider]; dup {
			return nil, fmt.Errorf("duplicate provider %q", p.Provider)
		}
		index[p.Provider] = p
	}

	// Ensure default_provider exists and matches enum
	if _, ok := index[ModelProvider(cfg.DefaultProvider)]; !ok {
		return nil, fmt.Errorf("default_provider %q not found among providers", cfg.DefaultProvider)
	}

	return &loaded{cfg: &cfg, byProvider: index}, nil
}

func validateConfig(c *Config) error {
	var errs []error
	if c.DefaultProvider == "" {
		errs = append(errs, errors.New("default_provider is required"))
	}
	if len(c.Providers) == 0 {
		errs = append(errs, errors.New("providers must not be empty"))
	}
	for i := range c.Providers {
		p := c.Providers[i]
		switch p.Provider {
		case ProviderDeepSeek, ProviderOpenAI, ProviderAnthropic, ProviderOllama:
		default:
			errs = append(errs, fmt.Errorf("providers[%d].provider %q is invalid", i, p.Provider))
		}
		if p.APIKey == "" && p.Provider != ProviderOllama {
			errs = append(errs, fmt.Errorf("providers[%d](%s).api_key is required", i, p.Provider))
		}
		if p.Model == "" {
			errs = append(errs, fmt.Errorf("providers[%d](%s).model is required", i, p.Provider))
		}
	}
	if len(errs) == 0 {
		return nil
	}
	// Collapse
	b := &strings.Builder{}
	for _, e := range errs {
		b.WriteString("- ")
		b.WriteString(e.Error())
		b.WriteByte('\n')
	}
	return fmt.Errorf("invalid configuration:\n%s", b.String())
}

// O(1) lookup with validated map
func (l *loaded) FindModel(provider ModelProvider) (*ProviderConfig, error) {
	if p, ok := l.byProvider[provider]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("provider %q not found", provider)
}
