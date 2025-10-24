package acp

import (
	"context"
	"log/slog"
	"time"
)

const defaultBarrierMaxWait = 250 * time.Millisecond

// waitTransportBarrier blocks until all previously assigned transportable events
// have been transported (or ctx/timeout is done). It logs a standard debug line
// with the stage, target seq, waited duration and outcome, then returns ok.
func waitTransportBarrier(ctx context.Context, seq *seqState, logger *slog.Logger, stage string) bool {
	if seq == nil {
		return true
	}

	target := seq.LastAssigned()
	started := time.Now()
	ok := seq.WaitTransported(ctx, target, WithTimeout(defaultBarrierMaxWait))
	waited := time.Since(started)

	if logger == nil {
		logger = slog.Default()
	}
	logger.Debug("transport.barrier", "stage", stage, "target.seq", target, "waited", waited, "ok", ok)

	return ok
}
