package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/midsbie/monke/internal/config"
	"gopkg.in/yaml.v3"
)

func runConfigInit(_ context.Context, _ []string) error {
	// Use workspace path if specified, otherwise current directory
	dir := "."
	if options.workspacePath != "" {
		dir = options.workspacePath
	}

	// Convert to absolute path for clear messaging
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("failed to resolve directory path: %w", err)
	}

	path := config.PathInDir(dir)
	absPath := filepath.Join(absDir, config.ConfigFileName)

	if _, err := os.Stat(path); err == nil {
		fmt.Printf("Configuration file already exists: %s\nOverwrite? (y/N) ", absPath)
		var response string
		fmt.Scanln(&response)
		if response != "y" && response != "Y" {
			fmt.Println("Aborting.")
			return nil
		}
	}

	cfg := config.Default()
	// Customize the default config for a more user-friendly init experience
	cfg.Models = []config.ModelEntry{
		{
			Name:     "openai",
			Provider: config.ProviderOpenAI,
			Model:    "gpt-5",
			APIKey:   "${OPENAI_API_KEY}",
		},
		{
			Name:     "anthropic",
			Provider: config.ProviderAnthropic,
			Model:    "claude-4.5-sonnet",
			APIKey:   "${ANTHROPIC_API_KEY}",
		},
		{
			Name:     "deepseek",
			Provider: config.ProviderDeepSeek,
			Model:    "deepseek-chat",
			APIKey:   "${DEEPSEEK_API_KEY}",
		},
		{
			Name:     "gemini",
			Provider: config.ProviderGemini,
			Model:    "gemini-2.5-pro",
			APIKey:   "${GEMINI_API_KEY}",
		},
	}
	if len(cfg.Models) > 0 {
		cfg.Defaults.Model = cfg.Models[0].Name
	}

	cfg.Tools.Policies = map[string]config.ToolPolicy{}
	cfg.Tools.Policies["run_command"] = config.ToolPolicy{
		Allow: config.SubjectPatternSet{
			Subjects: []string{"git"},
		},
		Deny: config.SubjectPatternSet{
			Subjects: []string{"rm"},
		},
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	fmt.Printf("Configuration file created: %s\n", absPath)
	return nil
}
