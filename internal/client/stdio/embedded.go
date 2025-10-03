package stdio

import (
	"io"

	"github.com/midsbie/monke/internal/core"
	"github.com/midsbie/monke/internal/server/stdio"
	"github.com/rs/zerolog/log"
)

// NewEmbeddedClient creates a client that runs the server in-process
// This is useful for development and single-user scenarios where spawning
// a separate daemon process is unnecessary
func NewEmbeddedClient(engine core.Engine) (*Client, error) {
	log.Info().Msg("Creating embedded client (in-process server)")

	// Create bidirectional pipes
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()

	// Create server
	server := stdio.NewServer(engine, serverIn, serverOut)

	// Start server in background
	go func() {
		if err := server.Run(); err != nil {
			log.Error().Err(err).Msg("Embedded server error")
		}
	}()

	// Create client
	client := NewClient(clientIn, clientOut)

	log.Info().Msg("Embedded client created successfully")
	return client, nil
}
