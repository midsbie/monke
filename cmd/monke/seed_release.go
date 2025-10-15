//go:build release

package main

import "github.com/midsbie/monke/pkg/transcript"

// initSeedEvents is a no-op in release builds
// Seed events are disabled for production use
func (app *App) initSeedEvents(store transcript.Store) {
	// No-op in release builds
}
