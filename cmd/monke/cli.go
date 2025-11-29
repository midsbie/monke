package main

import (
	"context"
	"fmt"
	"os"

	"github.com/alecthomas/kong"
)

// commandFunc is the signature for command handlers
type commandFunc func(ctx context.Context) error

// cliConfig describes the Monke CLI shape for Kong.
type cliConfig struct {
	LogPath        string `name:"log" help:"Path to log file; omit to disable logging."`
	LogColorize    bool   `name:"log-colorize" help:"Colorize log output."`
	AgentMaxRounds int    `name:"agent-max-rounds" help:"Maximum number of agent rounds." default:"50"`
	AgentTimeout   int    `name:"agent-timeout" help:"Agent timeout in seconds." default:"1800"`
	ModelName      string `name:"model" help:"Name of the model to use (overrides config default)."`
	ConfigPath     string `name:"config" help:"Path to config file (default: $CWD/.monke.yaml)."`
	WorkspacePath  string `name:"workspace" short:"w" help:"Workspace root directory (defaults to CWD)."`

	// Commands
	TUI struct{} `cmd:"" help:"Run interactive TUI (default)."`

	Daemon struct{} `cmd:"" help:"Run as ACP stdio server."`

	Config struct {
		Init struct{} `cmd:"" help:"Create a new configuration file."`
	} `cmd:"" help:"Manage configuration."`

	Version struct{} `cmd:"" help:"Print version information."`
}

// parseCommand parses os.Args and routes to the appropriate command handler
func parseCommand(ctx context.Context) error {
	var cli cliConfig

	parser, err := kong.New(&cli,
		kong.Name("monke"),
		kong.Description("Monke is a code agent that assists with programming queries."),
	)
	if err != nil {
		return err
	}

	kctx, err := parser.Parse(os.Args[1:])
	if err != nil {
		return err
	}

	// Propagate parsed globals into the existing options struct used by
	// runPreCommand and the rest of the application.
	options.logPath = cli.LogPath
	options.logColorize = cli.LogColorize
	options.agentMaxRounds = cli.AgentMaxRounds
	options.agentTimeout = cli.AgentTimeout
	options.modelName = cli.ModelName
	options.configPath = cli.ConfigPath
	options.workspacePath = cli.WorkspacePath

	switch kctx.Command() {
	case "version":
		// Version does not need pre-command setup.
		return runVersion(ctx)
	case "daemon":
		if err := runPreCommand(); err != nil {
			return err
		}
		return runDaemonMode(ctx)
	case "config init":
		// Config init uses options.workspacePath; no additional setup.
		return runConfigInit(ctx, nil)
	default:
		// Default command: run the TUI. This covers both the bare
		// `monke` invocation and `monke` with only global flags.
		if err := runPreCommand(); err != nil {
			return err
		}
		return runTUI(ctx)
	}
}

// runDefault runs the default command (TUI)
func runDefault(ctx context.Context) error {
	if err := runPreCommand(); err != nil {
		return err
	}

	return runTUI(ctx)
}

// runVersion prints version information
func runVersion(ctx context.Context) error {
	// Version command doesn't need global flags or pre-command setup
	fmt.Printf("monke version %s (commit %s)\n", version, commit)
	return nil
}
