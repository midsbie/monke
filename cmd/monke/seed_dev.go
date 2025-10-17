//go:build !release

package main

import (
	"os"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/transcript/projector"
	"github.com/midsbie/monke/internal/types"
	"github.com/rs/zerolog/log"
)

var seededEvents = map[string]func(projector.Projector, time.Time){
	"burst":   seedEventsBurst,
	"error":   seedEventsWithError,
	"minimal": seedEventsMinimal,
	"complex": seedEventsComplex,
	"default": seedEventsDefault,
}

// initSeedEvents checks for seed mode and sends events if configured
// Only available in development builds
func (app *App) initSeedEvents(projr projector.Projector) {
	if seedMode := os.Getenv("MONKE_SEED_EVENTS"); seedMode != "" {
		go app.sendSeedEvents(seedMode, projr)
	}
}

// sendSeedEvents sends development seed events to populate the TUI
func (app *App) sendSeedEvents(mode string, proj projector.Projector) {
	if seed, ok := seededEvents[mode]; ok {
		log.Info().Str("mode", mode).Msg("Sending seed events")
		seed(proj, time.Now())
	} else {
		log.Warn().Str("mode", mode).Msg("Unknown seed mode, skipping")
	}
}

func seedEventsMinimal(proj projector.Projector, now time.Time) {
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "Hello! I'm ready to help you with your code. What would you like to work on?"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	proj.Apply([]events.Event{events.UsageUpdateEvent{At: now, Usage: types.TokenUsage{Input: 50, Output: 25, Cached: 0}}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.TerminatedEvent{At: now, StopReason: types.StopReasonEndTurn}})
}

func seedEventsWithError(proj projector.Projector, now time.Time) {
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "Let me try to read a configuration file that might not exist."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	now = now.Add(50 * time.Millisecond)

	proj.Apply([]events.Event{events.ToolCallStartEvent{At: now, CallID: "corr-003", Name: "Read file", Preview: "head -c 32768 config.yaml"}})
	now = now.Add(100 * time.Millisecond)

	proj.Apply([]events.Event{events.ErrorEvent{At: now, Message: "file not found: config.yaml", Code: events.ErrorCodeUnknown}})
	now = now.Add(50 * time.Millisecond)

	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "I encountered an error reading that file. Let me try an alternative approach using find to locate config files."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	now = now.Add(50 * time.Millisecond)

	proj.Apply([]events.Event{events.ToolCallStartEvent{At: now, CallID: "corr-004", Name: "Find files", Preview: "find . -type f -name '*config*'"}})
	now = now.Add(89 * time.Millisecond)
	proj.Apply([]events.Event{events.ToolResultEvent{At: now, CallID: "corr-004", Name: "Find files", Summary: "Found 3 files", Duration: 89 * time.Millisecond, Metrics: map[string]int{"files": 3}}})
	now = now.Add(50 * time.Millisecond)

	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "I found several config-related files. Let me check the .monke.yaml.example file instead."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	now = now.Add(50 * time.Millisecond)

	proj.Apply([]events.Event{events.TerminatedEvent{At: now, StopReason: types.StopReasonEndTurn}})
}

func seedEventsBurst(proj projector.Projector, _ time.Time) {
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "Let me try to read a configuration file that might not exist."}})
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-003", Name: "Read file", Preview: "head -c 32768 config.yaml"}})
	proj.Apply([]events.Event{events.ErrorEvent{At: time.Now(), Message: "file not found: config.yaml", Code: events.ErrorCodeUnknown}})
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "I encountered an error reading that file. Let me try an alternative approach using find to locate config files."}})
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-004", Name: "Find files", Preview: "find . -type f -name '*config*'"}})
	proj.Apply([]events.Event{events.ToolResultEvent{At: time.Now(), CallID: "corr-004", Name: "Find files", Summary: "Found 3 files", Duration: 89 * time.Millisecond, Metrics: map[string]int{"files": 3}}})
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "I found several config-related files. Let me check the .monke.yaml.example file instead."}})
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	proj.Apply([]events.Event{events.TerminatedEvent{At: time.Now(), StopReason: types.StopReasonEndTurn}})
}

func seedEventsComplex(proj projector.Projector, now time.Time) {
	// User asks to refactor code
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "I'll help you refactor that function. Let me first examine the current implementation."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	now = now.Add(50 * time.Millisecond)

	// Read the file with line window
	proj.Apply([]events.Event{events.ToolCallStartEvent{At: now, CallID: "corr-005", Name: "Read file", Preview: "sed -n '100,150p' internal/agent/agent.go"}})
	now = now.Add(38 * time.Millisecond)
	proj.Apply([]events.Event{events.ToolResultEvent{At: now, CallID: "corr-005", Name: "Read file", Summary: "Read 50 lines from internal/agent/agent.go (window around line 125)", Duration: 38 * time.Millisecond, Metrics: map[string]int{"lines": 50}}})
	now = now.Add(50 * time.Millisecond)

	// Analyze and suggest changes
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "I can see the function has some complexity. Let me search for similar patterns in the codebase."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	now = now.Add(50 * time.Millisecond)

	// Search for patterns with GREP_REPO
	proj.Apply([]events.Event{events.ToolCallStartEvent{At: now, CallID: "corr-006", Name: "Grep repository", Preview: "rg -n --color never -i -m 1000 -- func.*StreamWithToolExecution internal/"}})
	now = now.Add(156 * time.Millisecond)
	proj.Apply([]events.Event{events.ToolResultEvent{At: now, CallID: "corr-006", Name: "Grep repository", Summary: "Found 3 matches", Duration: 156 * time.Millisecond, Metrics: map[string]int{"matches": 3}}})
	now = now.Add(50 * time.Millisecond)

	// Find all Go files in agent directory
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "Let me also check what other files are in the agent package."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	now = now.Add(50 * time.Millisecond)

	proj.Apply([]events.Event{events.ToolCallStartEvent{At: now, CallID: "corr-007", Name: "Find files", Preview: "find internal/agent -type f -name *.go"}})
	now = now.Add(67 * time.Millisecond)
	proj.Apply([]events.Event{events.ToolResultEvent{At: now, CallID: "corr-007", Name: "Find files", Summary: "Found 6 files", Duration: 67 * time.Millisecond, Metrics: map[string]int{"files": 6}}})
	now = now.Add(50 * time.Millisecond)

	// Propose refactoring
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "Based on the analysis, here's my refactoring proposal:\n\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "```go\n// Extract the event forwarding into a separate method\nfunc (s *session) forwardEvents(stream *agent.Stream) {\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "    for ev := range stream.C {\n        select {\n        case s.events <- ev:\n        case <-s.ctx.Done():\n            return\n        }\n    }\n}\n```\n\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "This will improve:\n1. Code readability - clearer separation of concerns\n2. Testability - easier to mock and test event forwarding\n3. Maintainability - isolated logic is easier to modify\n\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "Would you like me to apply these changes?"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	proj.Apply([]events.Event{events.UsageUpdateEvent{At: now, Usage: types.TokenUsage{Input: 1250, Output: 420, Cached: 600}}})
	now = now.Add(50 * time.Millisecond)

	proj.Apply([]events.Event{events.TerminatedEvent{At: now, StopReason: types.StopReasonEndTurn}})
}

func seedEventsDefault(proj projector.Projector, now time.Time) {
	// Initial user message implied in conversation
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "I'll help you analyze the codebase structure. Let me start by exploring the directory layout."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	proj.Apply([]events.Event{events.UsageUpdateEvent{At: now, Usage: types.TokenUsage{Input: 150, Output: 45, Cached: 0}}})
	now = now.Add(50 * time.Millisecond)

	// Tool execution: LIST_DIR
	proj.Apply([]events.Event{events.ToolCallStartEvent{At: now, CallID: "corr-001", Name: "List directory", Preview: "ls -la ."}})
	now = now.Add(125 * time.Millisecond)
	proj.Apply([]events.Event{events.ToolResultEvent{At: now, CallID: "corr-001", Name: "List directory", Summary: "Listed 15 entries", Duration: 125 * time.Millisecond, Metrics: map[string]int{"entries": 15}}})
	now = now.Add(50 * time.Millisecond)

	// Assistant response after tool
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "I found the following structure:\n\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "```\ndrwxr-xr-x 2048 cmd/\ndrwxr-xr-x 4096 internal/\ndrwxr-xr-x 1024 pkg/\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "-rw-r--r-- 1543 go.mod\n-rw-r--r-- 8234 go.sum\n-rw-r--r-- 1089 LICENSE\n-rw-r--r-- 2341 README.md\n```\n\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "Let me read the main configuration file to understand the project better."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	proj.Apply([]events.Event{events.UsageUpdateEvent{At: now, Usage: types.TokenUsage{Input: 300, Output: 120, Cached: 150}}})
	now = now.Add(50 * time.Millisecond)

	// Another tool execution: READ_FILE
	proj.Apply([]events.Event{events.ToolCallStartEvent{At: now, CallID: "corr-002", Name: "Read file", Preview: "head -c 32768 go.mod"}})
	now = now.Add(45 * time.Millisecond)
	proj.Apply([]events.Event{events.ToolResultEvent{At: now, CallID: "corr-002", Name: "Read file", Summary: "Read 18 lines from go.mod", Duration: 45 * time.Millisecond, Metrics: map[string]int{"lines": 18}}})
	now = now.Add(50 * time.Millisecond)

	// Final assistant response
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "Based on the codebase analysis:\n\n**Project Structure:**\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "- This is a Go-based AI agent system called Monke\n- Uses a client-server architecture with protocol-based communication\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "- Implements a TUI (Terminal User Interface) using Bubble Tea\n- Core components are well-separated:\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "  - `internal/core`: Engine and session management\n  - `internal/agent`: Agent logic and tool execution\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "  - `pkg/protocol`: Communication protocol\n  - `internal/tui`: User interface\n\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "**Key Features:**\n- Tool execution with authorization flow\n- Streaming responses\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "- Token usage tracking\n- Workspace sandboxing\n\n"}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: now, Text: "The architecture allows for multiple client types (TUI, CLI, web) to connect to a single daemon."}})
	now = now.Add(50 * time.Millisecond)
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: now}})
	proj.Apply([]events.Event{events.UsageUpdateEvent{At: now, Usage: types.TokenUsage{Input: 500, Output: 280, Cached: 300}}})
	now = now.Add(50 * time.Millisecond)

	// Terminated event
	proj.Apply([]events.Event{events.TerminatedEvent{At: now, StopReason: types.StopReasonEndTurn}})
}
