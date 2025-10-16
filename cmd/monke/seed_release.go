//go:build release

package main

import "github.com/midsbie/monke/internal/transcript/projector"

// initSeedEvents is a no-op in release builds
// Seed events are disabled for production use
func (app *App) initSeedEvents(projr projector.Projector) {
	// No-op in release builds
}
