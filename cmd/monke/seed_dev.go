//go:build !release

package main

import (
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/transcript/projector"
	"github.com/midsbie/monke/internal/types"
	"github.com/rs/zerolog/log"
)

var seededEvents = map[string]func(projector.Projector){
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
		cfg := loadSeedLatencyCfg()
		seedLatCfg = cfg
		if cfg.max == 0 {
			log.Info().Str("mode", mode).Msg("Sending seed events (burst mode)")
		} else {
			log.Info().
				Str("mode", mode).
				Dur("latency.min", cfg.min).
				Dur("latency.max", cfg.max).
				Bool("latency.jitter", cfg.jitter).
				Msg("Sending seed events")
		}
		seed(proj)
	} else {
		log.Warn().Str("mode", mode).Msg("Unknown seed mode, skipping")
	}
}

// Seed latency configuration and helpers
type seedLatencyCfg struct {
	min, max time.Duration
	jitter   bool
	rng      *rand.Rand
}

var seedLatCfg seedLatencyCfg

func loadSeedLatencyCfg() seedLatencyCfg {
	// Defaults
	min := 250 * time.Millisecond
	max := time.Second
	jitter := true

	if s := os.Getenv("MONKE_SEED_LATENCY_MIN"); s != "" {
		if d, err := time.ParseDuration(s); err == nil && d >= 0 {
			min = d
		}
	}
	if s := os.Getenv("MONKE_SEED_LATENCY_MAX"); s != "" {
		if d, err := time.ParseDuration(s); err == nil && d >= 0 {
			max = d
		}
	}
	if s := strings.ToLower(os.Getenv("MONKE_SEED_LATENCY_JITTER")); s != "" {
		if s == "off" || s == "false" || s == "0" {
			jitter = false
		}
	}

	// Burst mode toggle
	if max == 0 {
		min = 0
		jitter = false
	}
	if min > max && max > 0 {
		min, max = max, min
	}

	return seedLatencyCfg{
		min:    min,
		max:    max,
		jitter: jitter,
		rng:    rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func maybeSleep() {
	cfg := seedLatCfg
	if cfg.max == 0 {
		return // burst mode
	}
	var d time.Duration
	if !cfg.jitter || cfg.min == cfg.max {
		d = cfg.max
	} else {
		span := cfg.max - cfg.min
		if span <= 0 {
			d = cfg.max
		} else {
			// Inclusive range [min, max]
			n := cfg.rng.Int63n(int64(span))
			d = cfg.min + time.Duration(n)
		}
	}
	if d > 0 {
		time.Sleep(d)
	}
}

func seedEventsMinimal(proj projector.Projector) {
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "Hello! I'm ready to help you with your code. What would you like to work on?"}})
	maybeSleep()
	proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	proj.Apply([]events.Event{events.UsageUpdateEvent{At: time.Now(), Usage: types.TokenUsage{Input: 50, Output: 25, Cached: 0}}})

	proj.Apply([]events.Event{events.TerminatedEvent{At: time.Now(), StopReason: types.StopReasonEndTurn}})
}

func seedEventsWithError(proj projector.Projector) {
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "Let me try to read a configuration file that might not exist."}})
	{
		maybeSleep()

		proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-003", Name: "Read file", Preview: "head -c 32768 config.yaml"}})
		maybeSleep()

		proj.Apply([]events.Event{events.ErrorEvent{At: time.Now(), Message: "file not found: config.yaml", Code: events.ErrorCodeUnknown}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	}

	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "I encountered an error reading that file. Let me try an alternative approach using find to locate config files."}})
	{
		maybeSleep()

		proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-004", Name: "Find files", Preview: "find . -type f -name '*config*'"}})
		maybeSleep()
		proj.Apply([]events.Event{events.ToolResultEvent{At: time.Now(), CallID: "corr-004", Name: "Find files", Summary: "Found 3 files", Duration: 89 * time.Millisecond, Metrics: map[string]int{"files": 3}}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	}

	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "I found several config-related files. Let me check the .monke.yaml.example file instead."}})
	{
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	}

	proj.Apply([]events.Event{events.TerminatedEvent{At: time.Now(), StopReason: types.StopReasonEndTurn}})
}

func seedEventsComplex(proj projector.Projector) {
	// User asks to refactor code
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "I'll help you refactor that function. Let me first examine the current implementation."}})
	{
		maybeSleep()

		// Read the file with line window
		proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-005", Name: "Read file", Preview: "sed -n '100,150p' internal/agent/agent.go"}})
		maybeSleep()
		proj.Apply([]events.Event{events.ToolResultEvent{At: time.Now(), CallID: "corr-005", Name: "Read file", Summary: "Read 50 lines from internal/agent/agent.go (window around line 125)", Duration: 38 * time.Millisecond, Metrics: map[string]int{"lines": 50}}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	}

	// Analyze and suggest changes
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "I can see the function has some complexity. Let me search for similar patterns in the codebase."}})
	{
		maybeSleep()

		// Search for patterns with GREP_REPO
		proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-006", Name: "Grep repository", Preview: "rg -n --color never -i -m 1000 -- func.*StreamWithToolExecution internal/"}})
		maybeSleep()
		proj.Apply([]events.Event{events.ToolResultEvent{At: time.Now(), CallID: "corr-006", Name: "Grep repository", Summary: "Found 3 matches", Duration: 156 * time.Millisecond, Metrics: map[string]int{"matches": 3}}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	}

	// Find all Go files in agent directory
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "Let me also check what other files are in the agent package."}})
	{
		maybeSleep()

		proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-007", Name: "Find files", Preview: "find internal/agent -type f -name *.go"}})
		maybeSleep()
		proj.Apply([]events.Event{events.ToolResultEvent{At: time.Now(), CallID: "corr-007", Name: "Find files", Summary: "Found 6 files", Duration: 67 * time.Millisecond, Metrics: map[string]int{"files": 6}}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
	}

	// Propose refactoring
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "Based on the analysis, here's my refactoring proposal:\n\n"}})
	{
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "```go\n// Extract the event forwarding into a separate method\nfunc (s *session) forwardEvents(stream *agent.Stream) {\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "    for ev := range stream.C {\n        select {\n        case s.events <- ev:\n        case <-s.ctx.Done():\n            return\n        }\n    }\n}\n```\n\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "This will improve:\n1. Code readability - clearer separation of concerns\n2. Testability - easier to mock and test event forwarding\n3. Maintainability - isolated logic is easier to modify\n\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "Would you like me to apply these changes?"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
		proj.Apply([]events.Event{events.UsageUpdateEvent{At: time.Now(), Usage: types.TokenUsage{Input: 1250, Output: 420, Cached: 600}}})
	}

	proj.Apply([]events.Event{events.TerminatedEvent{At: time.Now(), StopReason: types.StopReasonEndTurn}})
}

func seedEventsDefault(proj projector.Projector) {
	// Initial user message implied in conversation
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "I'll help you analyze the codebase structure. Let me start by exploring the directory layout."}})
	{
		maybeSleep()
		// Tool execution: LIST_DIR
		proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-001", Name: "List directory", Preview: "ls -la ."}})
		maybeSleep()
		proj.Apply([]events.Event{events.ToolResultEvent{At: time.Now(), CallID: "corr-001", Name: "List directory", Summary: "Listed 15 entries", Duration: 125 * time.Millisecond, Metrics: map[string]int{"entries": 15}}})
		maybeSleep()

		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
		proj.Apply([]events.Event{events.UsageUpdateEvent{At: time.Now(), Usage: types.TokenUsage{Input: 150, Output: 45, Cached: 0}}})
	}

	// Assistant response after tool
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "I found the following structure:\n\n"}})
	{
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "```\ndrwxr-xr-x 2048 cmd/\ndrwxr-xr-x 4096 internal/\ndrwxr-xr-x 1024 pkg/\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "-rw-r--r-- 1543 go.mod\n-rw-r--r-- 8234 go.sum\n-rw-r--r-- 1089 LICENSE\n-rw-r--r-- 2341 README.md\n```\n\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "Let me read the main configuration file to understand the project better."}})
		maybeSleep()

		// Another tool execution: READ_FILE
		proj.Apply([]events.Event{events.ToolCallStartEvent{At: time.Now(), CallID: "corr-002", Name: "Read file", Preview: "head -c 32768 go.mod"}})
		maybeSleep()
		proj.Apply([]events.Event{events.ToolResultEvent{At: time.Now(), CallID: "corr-002", Name: "Read file", Summary: "Read 18 lines from go.mod", Duration: 45 * time.Millisecond, Metrics: map[string]int{"lines": 18}}})
		maybeSleep()

		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
		proj.Apply([]events.Event{events.UsageUpdateEvent{At: time.Now(), Usage: types.TokenUsage{Input: 300, Output: 120, Cached: 150}}})
	}

	// Final assistant response
	proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "Based on the codebase analysis:\n\n**Project Structure:**\n"}})
	{
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "- This is a Go-based AI agent system called Monke\n- Uses a client-server architecture with protocol-based communication\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "- Implements a TUI (Terminal User Interface) using Bubble Tea\n- Core components are well-separated:\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "  - `internal/core`: Engine and session management\n  - `internal/agent`: Agent logic and tool execution\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "  - `pkg/protocol`: Communication protocol\n  - `internal/tui`: User interface\n\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "**Key Features:**\n- Tool execution with authorization flow\n- Streaming responses\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "- Token usage tracking\n- Workspace sandboxing\n\n"}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantChunkEvent{At: time.Now(), Text: "The architecture allows for multiple client types (TUI, CLI, web) to connect to a single daemon."}})
		maybeSleep()
		proj.Apply([]events.Event{events.AssistantDoneEvent{At: time.Now()}})
		proj.Apply([]events.Event{events.UsageUpdateEvent{At: time.Now(), Usage: types.TokenUsage{Input: 500, Output: 280, Cached: 300}}})
	}

	// Terminated event
	proj.Apply([]events.Event{events.TerminatedEvent{At: time.Now(), StopReason: types.StopReasonEndTurn}})
}
