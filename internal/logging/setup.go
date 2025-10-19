package logging

import (
	"io"
	"log/slog"
	"os"
)

var defaultLogger = slog.Default()

// SetupLogger configures slog based on the provided path.
// If path == "", logging is disabled completely.
func SetupLogger(path string) (io.Closer, error) {
	if path == "" {
		// Disable all logs
		defaultLogger = slog.New(slog.NewTextHandler(io.Discard, nil))
		slog.SetDefault(defaultLogger)
		return nil, nil
	}

	// Open (append) the file with sensible perms
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}

	// Create a text handler optimized for readability
	handler := slog.NewTextHandler(f, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// Shorten time format for readability
			if a.Key == slog.TimeKey {
				return slog.String("time", a.Value.Time().Format("2006-01-02T15:04:05.000Z07:00"))
			}
			return a
		},
	})

	defaultLogger = slog.New(handler)
	slog.SetDefault(defaultLogger)

	return f, nil
}

// Sub creates a child logger with the specified component name and additional attributes.
func Sub(component string, attrs ...slog.Attr) *slog.Logger {
	return SubLogger(defaultLogger, component, attrs...)
}

// SubLogger creates a child logger from an existing logger with the specified component and attributes.
func SubLogger(logger *slog.Logger, component string, attrs ...slog.Attr) *slog.Logger {
	// Start with component attribute
	allAttrs := make([]any, 0, len(attrs)+1)
	allAttrs = append(allAttrs, slog.String("component", component))

	// Add additional attributes
	for _, attr := range attrs {
		allAttrs = append(allAttrs, attr)
	}

	return logger.With(allAttrs...)
}
