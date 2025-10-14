//go:build !release

package main

import (
	// 	"fmt"
	"os"
	// "github.com/midsbie/monke/internal/client/stdio"
	// "github.com/rs/zerolog/log"
)

// initSeedEvents checks for seed mode and sends events if configured
// Only available in development builds
func (app *App) initSeedEvents() {
	if seedMode := os.Getenv("MONKE_SEED_EVENTS"); seedMode != "" {
		go app.sendSeedEvents(seedMode)
	}
}

// sendSeedEvents sends development seed events to populate the TUI
func (app *App) sendSeedEvents(mode string) {
	// 	var events []stdio.ClientEvent

	// 	switch mode {
	// 	case "auth":
	// 		events = stdio.SeedEventsAuth()
	// 	case "minimal":
	// 		events = stdio.SeedEventsMinimal()
	// 	case "error":
	// 		events = stdio.SeedEventsWithError()
	// 	case "complex":
	// 		events = stdio.SeedEventsComplex()
	// 	default:
	// 		events = stdio.SeedEvents()
	// 	}

	// 	log.Info().Str("mode", mode).Msg("Sending seed events")

	// 	// Send events with slight delays to simulate real interaction
	// 	for _, ev := range events {
	// 		// Convert ErrorEvent placeholder to actual error
	// 		if errEv, ok := ev.(stdio.ErrorEvent); ok && errEv.Err == nil {
	// 			ev = stdio.ErrorEvent{Err: fmt.Errorf("file not found: config.yaml")}
	// 		}

	//		if app.adapter != nil {
	//			app.adapter.Forward(ev)
	//		}
	//	}
}
