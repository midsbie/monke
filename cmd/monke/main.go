package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	cmdconf "github.com/midsbie/monke/cmd/monke/internal/config"
	"github.com/midsbie/monke/cmd/monke/internal/sessionruntime"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/workspace"
)

type monkeOptions struct {
	logPath       string // set by --log
	logColorize   bool   // set by --log-colorize
	workspacePath string // set by --workspace/-w

	agentMaxRounds int
	agentTimeout   int
	modelName      string
	configPath     string
}

const (
	version = "dev"
	commit  = "unknown"
)

var options monkeOptions
var conf config.Config
var ws *workspace.Workspace
var promptLoader *prompts.Loader
var logFile *os.File

func main() {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)

	if err := run(ctx); err != nil {
		if errors.Is(err, ErrQuit) || errors.Is(err, ErrTerminated) {
			fmt.Println("Goodbye!")
			return
		}

		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	defer closeLogger()
	return parseCommand(ctx)
}

func runPreCommand() (err error) {
	logFile, err = func() (*os.File, error) {
		if options.logPath == "" {
			return nil, nil
		}

		// Open (append) the file with sensible perms
		f, err := os.OpenFile(options.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return nil, err
		}
		return f, nil
	}()
	if err != nil {
		return fmt.Errorf("failed to create log file: %w", err)
	}

	err = logging.SetupLogger(logFile)
	if err != nil {
		return fmt.Errorf("failed to set up logger: %w", err)
	}

	ws, err = func() (*workspace.Workspace, error) {
		if options.workspacePath != "" {
			return workspace.New(options.workspacePath)
		}
		return workspace.NewFromCWD()
	}()
	if err != nil {
		return fmt.Errorf("failed to initialize workspace: %w", err)
	}
	slog.Info("Workspace initialized", "workspace.root", ws.Root().Abs())

	c, err := cmdconf.Load(options.configPath, ws)
	if err != nil {
		return err
	} else if c == nil {
		return fmt.Errorf("no configuration loaded")
	}
	conf = *c
	slog.Info("Configuration loaded",
		"models", len(conf.Models),
		"default_model", conf.Defaults.Model)

	promptsDir := os.Getenv("MONKE_PROMPTS_DIR")
	if conf.Defaults.PromptsDir != "" {
		promptsDir = conf.Defaults.PromptsDir
	}
	promptLoader = prompts.NewLoader(promptsDir)
	if promptsDir != "" {
		slog.Info("Using custom prompts directory", "prompts.dir", promptsDir)
	} else {
		slog.Info("Using embedded prompts only")
	}

	slog.Info("Starting monke", "version", version, "commit", commit)
	return nil
}

func runTUI(ctx context.Context) error {
	rt, err := sessionruntime.NewRuntime(
		ctx,
		ws,
		newDaemon,
		newClientConnection,
	)
	if err != nil {
		return fmt.Errorf("Failed to initialize session runtime: %w", err)
	}

	tm := transcript.NewTranscriptModel()
	sb := NewSessionBus()
	app := NewApp(rt, ws, tm, sb)
	return app.Run(ctx)
}

func closeLogger() {
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
}
