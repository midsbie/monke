package config

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/workspace"
)

func Load(path string, ws *workspace.Workspace) (*config.Config, error) {
	if path != "" {
		c, err := config.Load(path)
		if err != nil {
			return nil, fmt.Errorf("failed to load config: %w", err)
		}
		slog.Info("Configuration loaded", "config.path", path)
		return c, nil
	} else if c, p, err := config.TryLoadFromRoot(ws.Root().Abs()); err == nil {
		slog.Info("Configuration loaded", "config.path", p)
		return c, nil
	} else if !os.IsNotExist(err) {
		slog.Warn("Failed to load configuration from workspace root; checking user config directory", "error", err)
	}

	if userConfigPath, err := config.UserConfigPath(); err != nil {
		slog.Warn("Failed to get user config directory; using env defaults", "error", err)
	} else if c, err := config.Load(userConfigPath); err == nil {
		return c, nil
	} else if !os.IsNotExist(err) {
		slog.Warn("Failed to load config from user directory; falling back to env defaults", "error", err)
	}

	slog.Info("Falling back to environment defaults for configuration")
	return config.Default(), nil
}
