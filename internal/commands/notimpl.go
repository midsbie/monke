package commands

import (
	"context"
	"github.com/midsbie/monke/internal/transcript"
	"time"
)

// NotImplemented returns a handler that displays a fixed message.
func NotImplemented(msg string) Handler {
	return func(_ context.Context, _ []string, d Deps) error {
		d.Store.Append(transcript.Error{At: time.Now(), Msg: msg})
		return nil
	}
}
