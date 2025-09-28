package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/pkg/ioline"
	"github.com/rs/zerolog/log"
)

func main() {
	if c, err := logging.SetupLogger("/tmp/monke.log"); err != nil {
		fmt.Fprintln(os.Stderr, "failed to set up logging:", err)
		os.Exit(1)
	} else if c != nil {
		defer c.Close()
	}

	log.Info().Msg("Starting ioline demo")
	ctx := context.Background()
	ed := ioline.NewEditor(os.Stdin, os.Stdout)
	for {
		line, err := ed.ReadLine(ctx, "> ")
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
