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

	return f, nil
}
