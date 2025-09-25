package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	version = "dev"
	commit  = "unknown"

	logPath     string    // set by --log
	logColorize bool      // set by --log-colorize
	logCloser   io.Closer // closed after Execute()

	maxToolRounds int
	modelName     string
	configPath    string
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
			c, err := setupLogger(logPath)
			if err != nil {
				return fmt.Errorf("failed to set up logger: %w", err)
			}
			logCloser = c
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.run(ctx)
		},
	}

	rootCmd.PersistentFlags().StringVar(&logPath, "log", "", "Path to log file; omit to disable logging")
	rootCmd.PersistentFlags().BoolVar(&logColorize, "log-colorize", false, "Colorize log output")
	rootCmd.PersistentFlags().IntVar(&maxToolRounds, "max-tool-rounds", 10, "Maximum number of tool rounds")
	// rootCmd.PersistentFlags().StringVar(&configPath, "config", ".monke.yaml", "Path to the configuration file")
	rootCmd.PersistentFlags().StringVar(&modelName, "model", "", "Name of the model to use (overrides config default)")

	rootCmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("monke version %s (commit %s)\n", version, commit)
		},
	})

	defer closeLogger()
	return rootCmd.Execute()
}

// setupLogger configures zerolog based on the provided path.
// If path == "", logging is disabled completely.
func setupLogger(path string) (io.Closer, error) {
	if path == "" {
		// Disable all logs
		zerolog.SetGlobalLevel(zerolog.Disabled)
		log.Logger = zerolog.New(io.Discard)
		return nil, nil
	}

	// Open (append) the file with sensible perms
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}

	zerolog.SetGlobalLevel(zerolog.InfoLevel) // adjust if you want debug
	log.Logger = log.Output(zerolog.ConsoleWriter{
		Out:     zerolog.SyncWriter(f),
		NoColor: !logColorize,
		// Human-friendly timestamp with milliseconds
		FormatTimestamp: func(t any) string {
			switch tt := t.(type) {
			case string:
				return tt
			case time.Time:
				return tt.Format("2006-01-02 15:04:05.000")
			default:
				return ""
			}
		},
	})

	// Optional: an initial log line—will be a no-op if logging is disabled
	log.Info().Str("version", version).Str("commit", commit).Msg("Starting monke")

	return f, nil
}

func closeLogger() {
	if logCloser != nil {
		_ = logCloser.Close()
		logCloser = nil
	}
}
