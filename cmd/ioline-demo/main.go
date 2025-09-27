package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/midsbie/monke/pkg/ioline"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	setupLogger("/tmp/monke.log")

	ed := ioline.NewEditor(os.Stdin, os.Stdout)

	for {
		line, err := ed.ReadLine("> ")
		log.Debug().Err(err).Str("line", string(line)).Msg("line read")
		if err != nil {
			if err == io.EOF {
				fmt.Fprintln(os.Stdout)
				break
			}
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		// For now, just echo the line back to show it works.
		fmt.Fprintf(os.Stdout, "echo: %s\n", line)
	}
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

	zerolog.SetGlobalLevel(zerolog.DebugLevel)
	log.Logger = log.Output(zerolog.ConsoleWriter{
		Out:     zerolog.SyncWriter(f),
		NoColor: true,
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

	log.Info().Msg("Starting monke editor")
	return f, nil
}
