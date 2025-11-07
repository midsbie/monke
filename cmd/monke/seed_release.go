//go:build release

package main

import "github.com/midsbie/monke/internal/transcript"

// initSeedEvents is a no-op in release builds
// Seed events are disabled for production use
func (app *App) initSeedEvents(projr *transcript.TranscriptModel) {
	// No-op in release builds
}
