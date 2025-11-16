package main

import (
	"fmt"
	"os"

	"github.com/midsbie/monke/internal/config"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage configuration",
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a new configuration file",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := config.PathInDir(".")
		if _, err := os.Stat(path); err == nil {
			fmt.Printf("Configuration file already exists at %s. Overwrite? (y/N) ", path)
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

		fmt.Printf("Configuration file created at %s\n", path)
		return nil
	},
}

func init() {
	configCmd.AddCommand(configInitCmd)
}
