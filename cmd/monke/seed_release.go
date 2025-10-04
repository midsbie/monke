//go:build release

package main

// initSeedEvents is a no-op in release builds
// Seed events are disabled for production use
func (app *App) initSeedEvents() {
	// No-op in release builds
}
