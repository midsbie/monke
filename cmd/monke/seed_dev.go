//go:build !release

package main

import (
	"os"
	"time"

	"github.com/midsbie/monke/pkg/transcript"
	"github.com/rs/zerolog/log"
)

// initSeedEvents checks for seed mode and sends events if configured
// Only available in development builds
func (app *App) initSeedEvents(store transcript.Store) {
	if seedMode := os.Getenv("MONKE_SEED_EVENTS"); seedMode != "" {
		go app.sendSeedEvents(seedMode, store)
	}
}

// sendSeedEvents sends development seed events to populate the TUI
func (app *App) sendSeedEvents(mode string, store transcript.Store) {
	log.Info().Str("mode", mode).Msg("Sending seed events")

	// Small delay to let UI initialize
	time.Sleep(100 * time.Millisecond)

	now := time.Now()

	switch mode {
	case "minimal":
		app.seedEventsMinimal(store, now)
	case "error":
		app.seedEventsWithError(store, now)
	case "complex":
		app.seedEventsComplex(store, now)
	default:
		app.seedEventsDefault(store, now)
	}
}

// seedEventsMinimal returns a minimal set of events for quick testing
func (app *App) seedEventsMinimal(store transcript.Store, now time.Time) {
	store.Append(transcript.AssistantDelta{At: now, Text: "Hello! I'm ready to help you with your code. What would you like to work on?"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	store.Append(transcript.Usage{At: now, In: 50, Out: 25, Cached: 0})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.Terminated{At: now, StopReason: transcript.StopReasonEndTurn})
}

// seedEventsWithError returns seed events including a sample error
func (app *App) seedEventsWithError(store transcript.Store, now time.Time) {
	store.Append(transcript.AssistantDelta{At: now, Text: "Let me try to read a configuration file that might not exist."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	now = now.Add(50 * time.Millisecond)

	store.Append(transcript.ToolStart{At: now, CorrID: "corr-003", Name: "Read file", Preview: "head -c 32768 config.yaml"})
	now = now.Add(100 * time.Millisecond)

	store.Append(transcript.Error{At: now, Msg: "file not found: config.yaml"})
	now = now.Add(50 * time.Millisecond)

	store.Append(transcript.AssistantDelta{At: now, Text: "I encountered an error reading that file. Let me try an alternative approach using find to locate config files."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	now = now.Add(50 * time.Millisecond)

	store.Append(transcript.ToolStart{At: now, CorrID: "corr-004", Name: "Find files", Preview: "find . -type f -name '*config*'"})
	now = now.Add(89 * time.Millisecond)
	store.Append(transcript.ToolEnd{
		At:      now,
		CorrID:  "corr-004",
		Name:    "Find files",
		Summary: "Found 3 files",
		Ms:      89,
		Metrics: map[string]int{"files": 3},
	})
	now = now.Add(50 * time.Millisecond)

	store.Append(transcript.AssistantDelta{At: now, Text: "I found several config-related files. Let me check the .monke.yaml.example file instead."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	now = now.Add(50 * time.Millisecond)

	store.Append(transcript.Terminated{At: now, StopReason: transcript.StopReasonEndTurn})
}

// seedEventsComplex returns a complex conversation with multiple tool calls
func (app *App) seedEventsComplex(store transcript.Store, now time.Time) {
	// User asks to refactor code
	store.Append(transcript.AssistantDelta{At: now, Text: "I'll help you refactor that function. Let me first examine the current implementation."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	now = now.Add(50 * time.Millisecond)

	// Read the file with line window
	store.Append(transcript.ToolStart{At: now, CorrID: "corr-005", Name: "Read file", Preview: "sed -n '100,150p' internal/agent/agent.go"})
	now = now.Add(38 * time.Millisecond)
	store.Append(transcript.ToolEnd{
		At:      now,
		CorrID:  "corr-005",
		Name:    "Read file",
		Summary: "Read 50 lines from internal/agent/agent.go (window around line 125)",
		Ms:      38,
		Metrics: map[string]int{"lines": 50},
	})
	now = now.Add(50 * time.Millisecond)

	// Analyze and suggest changes
	store.Append(transcript.AssistantDelta{At: now, Text: "I can see the function has some complexity. Let me search for similar patterns in the codebase."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	now = now.Add(50 * time.Millisecond)

	// Search for patterns with GREP_REPO
	store.Append(transcript.ToolStart{At: now, CorrID: "corr-006", Name: "Grep repository", Preview: "rg -n --color never -i -m 1000 -- func.*StreamWithToolExecution internal/"})
	now = now.Add(156 * time.Millisecond)
	store.Append(transcript.ToolEnd{
		At:      now,
		CorrID:  "corr-006",
		Name:    "Grep repository",
		Summary: "Found 3 matches",
		Ms:      156,
		Metrics: map[string]int{"matches": 3},
	})
	now = now.Add(50 * time.Millisecond)

	// Find all Go files in agent directory
	store.Append(transcript.AssistantDelta{At: now, Text: "Let me also check what other files are in the agent package."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	now = now.Add(50 * time.Millisecond)

	store.Append(transcript.ToolStart{At: now, CorrID: "corr-007", Name: "Find files", Preview: "find internal/agent -type f -name *.go"})
	now = now.Add(67 * time.Millisecond)
	store.Append(transcript.ToolEnd{
		At:      now,
		CorrID:  "corr-007",
		Name:    "Find files",
		Summary: "Found 6 files",
		Ms:      67,
		Metrics: map[string]int{"files": 6},
	})
	now = now.Add(50 * time.Millisecond)

	// Propose refactoring
	store.Append(transcript.AssistantDelta{At: now, Text: "Based on the analysis, here's my refactoring proposal:\n\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "```go\n// Extract the event forwarding into a separate method\nfunc (s *session) forwardEvents(stream *agent.Stream) {\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "    for ev := range stream.C {\n        select {\n        case s.events <- ev:\n        case <-s.ctx.Done():\n            return\n        }\n    }\n}\n```\n\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "This will improve:\n1. Code readability - clearer separation of concerns\n2. Testability - easier to mock and test event forwarding\n3. Maintainability - isolated logic is easier to modify\n\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "Would you like me to apply these changes?"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	store.Append(transcript.Usage{At: now, In: 1250, Out: 420, Cached: 600})
	now = now.Add(50 * time.Millisecond)

	store.Append(transcript.Terminated{At: now, StopReason: transcript.StopReasonEndTurn})
}

// seedEventsDefault returns a comprehensive set of example events for development/testing
func (app *App) seedEventsDefault(store transcript.Store, now time.Time) {
	// Initial user message implied in conversation
	store.Append(transcript.AssistantDelta{At: now, Text: "I'll help you analyze the codebase structure. Let me start by exploring the directory layout."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	store.Append(transcript.Usage{At: now, In: 150, Out: 45, Cached: 0})
	now = now.Add(50 * time.Millisecond)

	// Tool execution: LIST_DIR
	store.Append(transcript.ToolStart{At: now, CorrID: "corr-001", Name: "List directory", Preview: "ls -la ."})
	now = now.Add(125 * time.Millisecond)
	store.Append(transcript.ToolEnd{
		At:      now,
		CorrID:  "corr-001",
		Name:    "List directory",
		Summary: "Listed 15 entries",
		Ms:      125,
		Metrics: map[string]int{"entries": 15},
	})
	now = now.Add(50 * time.Millisecond)

	// Assistant response after tool
	store.Append(transcript.AssistantDelta{At: now, Text: "I found the following structure:\n\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "```\ndrwxr-xr-x 2048 cmd/\ndrwxr-xr-x 4096 internal/\ndrwxr-xr-x 1024 pkg/\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "-rw-r--r-- 1543 go.mod\n-rw-r--r-- 8234 go.sum\n-rw-r--r-- 1089 LICENSE\n-rw-r--r-- 2341 README.md\n```\n\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "Let me read the main configuration file to understand the project better."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	store.Append(transcript.Usage{At: now, In: 300, Out: 120, Cached: 150})
	now = now.Add(50 * time.Millisecond)

	// Another tool execution: READ_FILE
	store.Append(transcript.ToolStart{At: now, CorrID: "corr-002", Name: "Read file", Preview: "head -c 32768 go.mod"})
	now = now.Add(45 * time.Millisecond)
	store.Append(transcript.ToolEnd{
		At:      now,
		CorrID:  "corr-002",
		Name:    "Read file",
		Summary: "Read 18 lines from go.mod",
		Ms:      45,
		Metrics: map[string]int{"lines": 18},
	})
	now = now.Add(50 * time.Millisecond)

	// Final assistant response
	store.Append(transcript.AssistantDelta{At: now, Text: "Based on the codebase analysis:\n\n**Project Structure:**\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "- This is a Go-based AI agent system called Monke\n- Uses a client-server architecture with protocol-based communication\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "- Implements a TUI (Terminal User Interface) using Bubble Tea\n- Core components are well-separated:\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "  - `internal/core`: Engine and session management\n  - `internal/agent`: Agent logic and tool execution\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "  - `pkg/protocol`: Communication protocol\n  - `pkg/tui`: User interface\n\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "**Key Features:**\n- Tool execution with authorization flow\n- Streaming responses\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "- Token usage tracking\n- Workspace sandboxing\n\n"})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDelta{At: now, Text: "The architecture allows for multiple client types (TUI, CLI, web) to connect to a single daemon."})
	now = now.Add(50 * time.Millisecond)
	store.Append(transcript.AssistantDone{At: now})
	store.Append(transcript.Usage{At: now, In: 500, Out: 280, Cached: 300})
	now = now.Add(50 * time.Millisecond)

	// Terminated event
	store.Append(transcript.Terminated{At: now, StopReason: transcript.StopReasonEndTurn})
}
