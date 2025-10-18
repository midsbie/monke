package logging

import (
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// SetupLogger configures zerolog based on the provided path.
// If path == "", logging is disabled completely.
func SetupLogger(path string) (io.Closer, error) {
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

	zerolog.SetGlobalLevel(zerolog.TraceLevel)
	zerolog.TimeFieldFormat = time.RFC3339Nano

	log.Logger = log.Output(zerolog.ConsoleWriter{
		Out:        zerolog.SyncWriter(f),
		NoColor:    true,
		TimeFormat: "2006-01-02T15:04:05.000000000Z07:00",
	})

	return f, nil
}

func Sub(component string, with ...func(zerolog.Context) zerolog.Context) zerolog.Logger {
	return SubLogger(log.Logger, component, with...)
}

func SubLogger(logger zerolog.Logger, component string, with ...func(zerolog.Context) zerolog.Context) zerolog.Logger {
	l := logger.With().Str("component", component)
	for _, w := range with {
		l = w(l)
	}
	return l.Logger()
}
