package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/midsbie/monke/internal/strcase"
	"gopkg.in/yaml.v3"
)

const (
	// ConfigFileName is the standard config file name
	ConfigFileName = "monke.yaml"
	// ConfigDirName is the subdirectory under user config dir
	ConfigDirName = "monke"
)

// Provider types reused by model client factories
type ModelProvider string

const (
	ProviderAnthropic ModelProvider = "anthropic"
	ProviderDeepSeek  ModelProvider = "deepseek"
	ProviderGemini    ModelProvider = "gemini"
	ProviderOllama    ModelProvider = "ollama"
	ProviderOpenAI    ModelProvider = "openai"
	ProviderQwen      ModelProvider = "qwen"
)

type TUITheme string

const (
	TUIThemeAuto TUITheme = "auto"
)

// ProviderConfig is the minimal provider-specific configuration used by model clients
type ProviderConfig struct {
	Provider ModelProvider `yaml:"provider"`
	APIKey   string        `yaml:"api_key"`
	BaseURL  *string       `yaml:"base_url"`
	Model    string        `yaml:"model"`
}

func (c *ProviderConfig) BaseURLString() string {
	if c.BaseURL != nil {
		return *c.BaseURL
	}
	return ""
}

// New application config (v1)

type Config struct {
	Version  int           `yaml:"version"`
	Defaults Defaults      `yaml:"defaults"`
	Models   []ModelEntry  `yaml:"models"`
	Agent    AgentConfig   `yaml:"agent"`
	Tools    ToolsConfig   `yaml:"tools"`
	TUI      TUIConfig     `yaml:"tui"`
	Logging  LoggingConfig `yaml:"logging"`
}

type Defaults struct {
	Model          string `yaml:"model"`
	PromptsDir     string `yaml:"prompts_dir"`
	ReasoningModel string `yaml:"reasoning_model"`
}

type ModelEntry struct {
	Name             string        `yaml:"name"`
	Provider         ModelProvider `yaml:"provider"`
	Model            string        `yaml:"model"`
	APIKey           string        `yaml:"api_key"`
	BaseURL          *string       `yaml:"base_url"`
	DisableToolCalls bool          `yaml:"disable_tool_calls"`
	IsReasoning      bool          `yaml:"is_reasoning"`
}

func (m ModelEntry) ToProviderConfig() *ProviderConfig {
	return &ProviderConfig{
		Provider: m.Provider,
		APIKey:   m.APIKey,
		BaseURL:  m.BaseURL,
		Model:    m.Model,
	}
}

type AgentConfig struct {
	SystemPrompt string        `yaml:"system_prompt"`
	MaxRounds    int           `yaml:"max_rounds"`
	TimeoutStr   string        `yaml:"timeout"`
	Timeout      time.Duration `yaml:"-"`
}

type ToolsConfig struct {
	Policy ToolsPolicy `yaml:"policy"`
	// Optional per-tool policies keyed by tool name in lowercase snakecase (e.g., run_command)
	Policies map[string]ToolPolicy `yaml:"policies"`
}

type ToolsPolicy struct {
	AutoApproveSafe bool `yaml:"auto_approve_safe"`
}

// Generic per-tool policy using subject pattern sets only (no preview patterns).
type ToolPolicy struct {
	Allow SubjectPatternSet `yaml:"allow"`
	Deny  SubjectPatternSet `yaml:"deny"`
}

// SubjectPatternSet matches against a tool-provided subject variant.
type SubjectPatternSet struct {
	Subjects        []string `yaml:"subjects"`
	SubjectPatterns []string `yaml:"subject_patterns"`
}

type TUIConfig struct {
	Theme TUITheme `yaml:"theme"`
}

type LoggingConfig struct {
	Level    string `yaml:"level"`
	File     string `yaml:"file"`
	Colorize bool   `yaml:"colorize"`
	JSON     bool   `yaml:"json"`
}

// Load reads YAML file, expands ${VAR} with environment, and validates.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	expanded := os.Expand(string(data), func(key string) string {
		if key == "" {
			return ""
		}
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		return "${" + key + "}"
	})

	dec := yaml.NewDecoder(strings.NewReader(expanded))
	dec.KnownFields(true)

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse YAML %q: %w", path, err)
	}

	if err := cfg.finalizeAndValidate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// PathInDir returns the config file path within the given directory.
func PathInDir(dir string) string {
	return filepath.Join(dir, ConfigFileName)
}

// UserConfigPath returns the platform-specific user config directory path.
// Returns (path, nil) on success, ("", err) if unable to determine.
func UserConfigPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("get user config dir: %w", err)
	}
	return filepath.Join(configDir, ConfigDirName, ConfigFileName), nil
}

// TryLoadFromRoot loads monke.yaml from the provided root directory if present.
// Returns (cfg, path, nil) on success; (nil, "", os.ErrNotExist) if not found.
func TryLoadFromRoot(root string) (*Config, string, error) {
	if root == "" {
		return nil, "", errors.New("root cannot be empty")
	}
	p := PathInDir(root)
	if _, err := os.Stat(p); err != nil {
		return nil, "", err
	}
	cfg, err := Load(p)
	if err != nil {
		return nil, p, err
	}
	return cfg, p, nil
}

// Default creates a default config from environment variables.
// It is intended to be used when no config file is found.
func Default() *Config {
	c := &Config{
		Agent: AgentConfig{
			MaxRounds: 10,
		},
	}

	providers := []struct {
		provider ModelProvider
		apiKey   string
		model    string
	}{
		{ProviderDeepSeek, os.Getenv("DEEPSEEK_API_KEY"), "deepseek-chat"},
		{ProviderOpenAI, os.Getenv("OPENAI_API_KEY"), "gpt-5"},
		{ProviderAnthropic, os.Getenv("ANTHROPIC_API_KEY"), "claude-4.5-sonnet"},
		{ProviderGemini, os.Getenv("GEMINI_API_KEY"), "gemini-2.5-pro"},
	}

	for _, p := range providers {
		if p.apiKey != "" {
			c.Models = append(c.Models, ModelEntry{
				Name:     string(p.provider),
				Provider: p.provider,
				Model:    p.model,
				APIKey:   p.apiKey,
			})
		}
	}

	if len(c.Models) > 0 {
		c.Defaults.Model = c.Models[0].Name
	}

	if promptsDir := os.Getenv("MONKE_PROMPTS_DIR"); promptsDir != "" {
		c.Defaults.PromptsDir = promptsDir
	}

	c.TUI.Theme = TUIThemeAuto
	return c
}

func (c *Config) finalizeAndValidate() error {
	if c.Version != 0 && c.Version != 1 {
		return fmt.Errorf("unsupported config version: %d", c.Version)
	}

	// Parse agent timeout
	if c.Agent.TimeoutStr != "" {
		d, err := time.ParseDuration(c.Agent.TimeoutStr)
		if err != nil {
			return fmt.Errorf("invalid agent.timeout: %w", err)
		}
		c.Agent.Timeout = d
	}

	// Validate models
	names := map[string]struct{}{}
	for i, m := range c.Models {
		if m.Name == "" {
			return fmt.Errorf("models[%d].name is required", i)
		}
		if m.Model == "" {
			return fmt.Errorf("models[%d](%s).model is required", i, m.Name)
		}
		switch m.Provider {
		case ProviderDeepSeek, ProviderOpenAI, ProviderAnthropic, ProviderOllama, ProviderGemini:
		default:
			return fmt.Errorf("models[%d](%s).provider %q is invalid", i, m.Name, m.Provider)
		}
		if _, dup := names[m.Name]; dup {
			return fmt.Errorf("duplicate model name %q", m.Name)
		}
		names[m.Name] = struct{}{}
	}

	// Validate defaults.reasoning_model when provided
	if c.Defaults.ReasoningModel != "" {
		if _, ok := names[c.Defaults.ReasoningModel]; !ok {
			return fmt.Errorf("defaults.reasoning_model %q not found in models", c.Defaults.ReasoningModel)
		}
	}

	// Validate TUI theme
	if c.TUI.Theme == "" {
		c.TUI.Theme = TUIThemeAuto
	}

	switch c.TUI.Theme {
	case TUIThemeAuto:
	default:
		return fmt.Errorf("invalid tui.theme: %q", c.TUI.Theme)
	}

	// Tools policy: normalize optional maps/blocks and canonicalize policy keys
	if c.Tools.Policies == nil {
		c.Tools.Policies = make(map[string]ToolPolicy)
	} else {
		canon := make(map[string]ToolPolicy, len(c.Tools.Policies))
		for k, v := range c.Tools.Policies {
			canon[strcase.LowerSnake(k)] = v
		}
		c.Tools.Policies = canon
	}

	return nil
}

// PolicyFor returns the ToolPolicy for a given tool name, applying canonical
// lower_snakecase normalization to the key. Returns (zero, false) if not found.
func (tc ToolsConfig) PolicyFor(toolName string) (ToolPolicy, bool) {
	if len(tc.Policies) == 0 {
		return ToolPolicy{}, false
	}
	key := strcase.LowerSnake(toolName)
	pol, ok := tc.Policies[key]
	return pol, ok
}

// ResolveModel returns ProviderConfig for a given name, or for defaults.model if name is empty.
func (c *Config) ResolveModel(name string) (*ProviderConfig, error) {
	target := name
	if target == "" {
		target = c.Defaults.Model
	}
	if target == "" {
		return nil, fmt.Errorf("no model specified and no default model is configured")
	}
	for _, m := range c.Models {
		if m.Name == target {
			pc := m.ToProviderConfig()
			return pc, nil
		}
	}
	return nil, fmt.Errorf("model %q not found in configuration", target)
}

// ResolveModelEntry returns the full ModelEntry for a given name, or for defaults.model if name is empty.
func (c *Config) ResolveModelEntry(name string) (*ModelEntry, error) {
	target := name
	if target == "" {
		target = c.Defaults.Model
	}
	if target == "" {
		return nil, fmt.Errorf("no model specified and no default model is configured")
	}
	for i := range c.Models {
		m := &c.Models[i]
		if m.Name == target {
			return m, nil
		}
	}
	return nil, fmt.Errorf("model %q not found in configuration", target)
}
