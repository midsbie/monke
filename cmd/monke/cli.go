package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

// commandFunc is the signature for command handlers
type commandFunc func(ctx context.Context) error

// parseCommand parses os.Args and routes to the appropriate command handler
func parseCommand(ctx context.Context) error {
	if len(os.Args) < 2 {
		return runDefault(ctx)
	}

	subcommand := os.Args[1]

	// Handle help flags before anything else
	if subcommand == "-h" || subcommand == "--help" {
		printUsage(os.Stdout)
		return nil
	}

	// Route to subcommand
	switch subcommand {
	case "version":
		return runVersion(ctx)
	case "daemon":
		return runDaemon(ctx, os.Args[2:])
	case "config":
		return runConfig(ctx, os.Args[2:])
	default:
		// If it starts with "-", treat as flag for default command
		if len(subcommand) > 0 && subcommand[0] == '-' {
			return runDefault(ctx)
		}
		// Unknown subcommand
		return fmt.Errorf("unknown command %q\nRun 'monke --help' for usage.", subcommand)
	}
}

// parseGlobalFlags parses global flags that apply to all commands
func parseGlobalFlags(fs *flag.FlagSet, args []string) error {
	fs.StringVar(&options.logPath, "log", "", "Path to log file; omit to disable logging")
	fs.BoolVar(&options.logColorize, "log-colorize", false, "Colorize log output")
	fs.IntVar(&options.agentMaxRounds, "agent-max-rounds", 50, "Maximum number of agent rounds")
	fs.IntVar(&options.agentTimeout, "agent-timeout", int((30 * time.Minute).Seconds()), "Agent timeout in seconds")
	fs.StringVar(&options.modelName, "model", "", "Name of the model to use (overrides config default)")
	fs.StringVar(&options.configPath, "config", "", "Path to config file (default: $CWD/.monke.yaml)")
	fs.StringVar(&options.workspacePath, "workspace", "", "Workspace root directory (defaults to CWD)")
	fs.StringVar(&options.workspacePath, "w", "", "Workspace root directory (shorthand)")

	return fs.Parse(args)
}

// runDefault runs the default command (TUI)
func runDefault(ctx context.Context) error {
	fs := flag.NewFlagSet("monke", flag.ContinueOnError)
	fs.Usage = func() { printUsage(fs.Output()) }

	if err := parseGlobalFlags(fs, os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	// Run pre-command setup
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

// runDaemon runs the daemon mode with args
func runDaemon(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: monke daemon [flags]\n\n")
		fmt.Fprintf(fs.Output(), "Run as ACP stdio server.\n")
		fmt.Fprintf(fs.Output(), "Start monke in daemon mode, accepting ACP protocol over stdin/stdout for external clients.\n\n")
		fmt.Fprintf(fs.Output(), "Global Flags:\n")
		printGlobalFlags(fs.Output())
	}

	if err := parseGlobalFlags(fs, args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	if err := runPreCommand(); err != nil {
		return err
	}

	return runDaemonMode(ctx)
}

// runConfig handles the config subcommand
func runConfig(ctx context.Context, args []string) error {
	// Parse global flags first
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: monke config <subcommand> [flags]\n\n")
		fmt.Fprintf(fs.Output(), "Manage configuration.\n\n")
		fmt.Fprintf(fs.Output(), "Available subcommands:\n")
		fmt.Fprintf(fs.Output(), "  init    Create a new configuration file\n\n")
		fmt.Fprintf(fs.Output(), "Global Flags:\n")
		printGlobalFlags(fs.Output())
	}

	if err := parseGlobalFlags(fs, args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	// Get remaining args after flag parsing
	remainingArgs := fs.Args()

	if len(remainingArgs) == 0 {
		fmt.Fprintf(os.Stderr, "Error: config subcommand required\n\n")
		fmt.Fprintf(os.Stderr, "Usage: monke config <subcommand> [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Available subcommands:\n")
		fmt.Fprintf(os.Stderr, "  init    Create a new configuration file\n")
		return fmt.Errorf("config subcommand required")
	}

	subcommand := remainingArgs[0]
	subcommandArgs := []string{}
	if len(remainingArgs) > 1 {
		subcommandArgs = remainingArgs[1:]
	}

	switch subcommand {
	case "init":
		return runConfigInit(ctx, subcommandArgs)
	default:
		return fmt.Errorf("unknown config subcommand %q\nRun 'monke config --help' for usage.", subcommand)
	}
}

// printUsage prints the main usage information
func printUsage(w io.Writer) {
	fmt.Fprintf(w, "Monke is a code agent that assists with programming queries\n\n")
	fmt.Fprintf(w, "Usage:\n")
	fmt.Fprintf(w, "  monke [flags]\n")
	fmt.Fprintf(w, "  monke [command]\n\n")
	fmt.Fprintf(w, "Available Commands:\n")
	fmt.Fprintf(w, "  config      Manage configuration\n")
	fmt.Fprintf(w, "  daemon      Run as ACP stdio server\n")
	fmt.Fprintf(w, "  version     Print version information\n\n")
	fmt.Fprintf(w, "Flags:\n")
	printGlobalFlags(w)
	fmt.Fprintf(w, "\nUse \"monke [command] --help\" for more information about a command.\n")
}

// printGlobalFlags prints the global flags
func printGlobalFlags(w io.Writer) {
	fmt.Fprintf(w, "      --agent-max-rounds int   Maximum number of agent rounds (default 50)\n")
	fmt.Fprintf(w, "      --agent-timeout int      Agent timeout in seconds (default 1800)\n")
	fmt.Fprintf(w, "      --config string          Path to config file (default: $CWD/.monke.yaml)\n")
	fmt.Fprintf(w, "      --log string             Path to log file; omit to disable logging\n")
	fmt.Fprintf(w, "      --log-colorize           Colorize log output\n")
	fmt.Fprintf(w, "      --model string           Name of the model to use (overrides config default)\n")
	fmt.Fprintf(w, "  -w, --workspace string       Workspace root directory (defaults to CWD)\n")
}
