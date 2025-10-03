package main

import (
	"fmt"
	"os"

	"github.com/midsbie/monke/internal/core"
	"github.com/midsbie/monke/internal/server/stdio"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	// Setup logging
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	if os.Getenv("DEBUG") != "" {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}

	log.Info().Msg("Starting Monke daemon")

	// Get API key
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		log.Error().Msg("DEEPSEEK_API_KEY environment variable is not set")
		fmt.Fprintln(os.Stderr, "Error: DEEPSEEK_API_KEY environment variable is not set")
		os.Exit(1)
	}

	// Get prompts directory
	promptsDir := os.Getenv("MONKE_PROMPTS_DIR")
	if promptsDir != "" {
		log.Info().Str("prompts.dir", promptsDir).Msg("Using custom prompts directory")
	} else {
		log.Info().Msg("Using embedded prompts only")
	}

	// Create engine from defaults
	// Note: daemon mode doesn't use workspace sandbox yet - this will be added later
	engine, err := core.NewEngineFromDefaults(apiKey, promptsDir, nil)
	if err != nil {
		log.Error().Err(err).Msg("Failed to create engine")
		fmt.Fprintf(os.Stderr, "Error: failed to create engine: %v\n", err)
		os.Exit(1)
	}

	log.Info().Msg("Engine created successfully")

	// Create and run stdio server
	server := stdio.NewServer(engine, os.Stdin, os.Stdout)
	log.Info().Msg("Stdio server created, ready to accept connections")

	if err := server.Run(); err != nil {
		log.Error().Err(err).Msg("Server error")
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	log.Info().Msg("Server stopped")
}
