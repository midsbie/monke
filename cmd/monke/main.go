package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/midsbie/monke/internal/logging"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	version = "dev"
	commit  = "unknown"

	logPath     string    // set by --log
	logColorize bool      // set by --log-colorize
	logCloser   io.Closer // closed after Execute()

	agentMaxRounds int
	agentTimeout   int
	modelName      string
	configPath     string
)

func main() {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)

	app := &App{cancel: cancel}

	if err := run(ctx, app); err != nil {
		if errors.Is(err, ErrQuit) || errors.Is(err, ErrTerminated) {
			fmt.Println("Goodbye!")
			return
		}

		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, app *App) error {
	rootCmd := &cobra.Command{
		Use:           "monke",
		Short:         "A code agent that helps with programming tasks",
		Long:          "Monke is a code agent that assists with programming queries",
		SilenceUsage:  true,
		SilenceErrors: true,
		// Configure logging before any command runs
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			c, err := logging.SetupLogger(logPath)
			if err != nil {
				return fmt.Errorf("failed to set up logger: %w", err)
			}
			logCloser = c
			log.Info().Str("version", version).Str("commit", commit).Msg("Starting monke")
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runTUI(ctx)
		},
	}

	rootCmd.PersistentFlags().StringVar(&logPath, "log", "", "Path to log file; omit to disable logging")
	rootCmd.PersistentFlags().BoolVar(&logColorize, "log-colorize", false, "Colorize log output")
	rootCmd.PersistentFlags().IntVar(&agentMaxRounds, "agent-max-rounds", 50, "Maximum number of agent rounds")
	rootCmd.PersistentFlags().IntVar(&agentTimeout, "agent-timeout", 180, "Agent timeout in seconds")
	rootCmd.PersistentFlags().StringVar(&modelName, "model", "", "Name of the model to use (overrides config default)")

	rootCmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("monke version %s (commit %s)\n", version, commit)
		},
	})

	rootCmd.AddCommand(&cobra.Command{
		Use:   "daemon",
		Short: "Run as ACP stdio server",
		Long:  "Start monke in daemon mode, accepting ACP protocol over stdin/stdout for external clients",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDaemon(ctx)
		},
	})

	defer closeLogger()
	return rootCmd.Execute()
}

func closeLogger() {
	if logCloser != nil {
		_ = logCloser.Close()
		logCloser = nil
	}
}
