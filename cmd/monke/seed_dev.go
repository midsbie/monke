//go:build !release

package main

import (
	"log/slog"
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/transcript/projector"
	"github.com/midsbie/monke/internal/types"
)

var seededEvents = map[string]func(projector.Projector){
	"error":    seedEventsWithError,
	"minimal":  seedEventsMinimal,
	"complex":  seedEventsComplex,
	"default":  seedEventsDefault,
	"twoturns": seedEventsTwoTurns,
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
			slog.Info("Sending seed events (burst mode)", "mode", mode)
		} else {
			slog.Info("Sending seed events",
				"mode", mode,
				"latency.min", cfg.min,
				"latency.max", cfg.max,
				"latency.jitter", cfg.jitter)
		}
		seed(proj)
	} else {
		slog.Warn("Unknown seed mode, skipping", "mode", mode)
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

// usageTracker tracks cumulative token usage for seed events
type usageTracker struct {
	usage types.TokenUsage
}

func (u *usageTracker) addChunk(textLen int) *types.TokenUsage {
	// Simulate realistic token counts: roughly 1 token per 4 characters
	outputTokens := max(1, textLen/4)

	// Add some input tokens for context (grows with each response)
	inputTokens := 50 + u.usage.Output/2

	u.usage.Input += inputTokens
	u.usage.Output += outputTokens

	// Simulate some cache hits (10% of input tokens cached)
	if u.usage.Input > 100 {
		newCached := inputTokens / 10
		u.usage.Cached += newCached
	}

	return &types.TokenUsage{
		Input:  u.usage.Input,
		Cached: u.usage.Cached,
		Output: u.usage.Output,
	}
}

func seedEventsMinimal(proj projector.Projector) {
	usage := &usageTracker{}

	// Turn begin
	proj.Apply([]events.Event{events.NewTurnBegin()})
	maybeSleep()

	// Turn 1, Round 1
	t0 := "Hello there!"
	proj.Apply([]events.Event{events.NewUserText(t0)})
	maybeSleep()

	t1 := "Hello! I'm ready to help you with your code. What would you like to work on?"
	proj.Apply([]events.Event{events.NewAssistantChunk(t1, usage.addChunk(len(t1)))})
	maybeSleep()

	// Turn end
	proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonEndTurn)})
	// proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonCancelled)})
	// proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonError)})
	// proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonMaxTurnExceeded)})
	// proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonUnknown)})
}

func seedEventsWithError(proj projector.Projector) {
	usage := &usageTracker{}

	// Turn begin
	proj.Apply([]events.Event{events.NewTurnBegin()})
	maybeSleep()

	// Round 1
	t0 := "Review the contents of the `not_existent.yaml` configuration file."
	proj.Apply([]events.Event{events.NewUserText(t0)})
	maybeSleep()

	t1 := "Let me try to read that configuration file."
	proj.Apply([]events.Event{events.NewAssistantChunk(t1, usage.addChunk(len(t1)))})
	maybeSleep()

	proj.Apply([]events.Event{events.NewToolCallStart("corr-003", "Read file", "head -c 32768 config.yaml")})
	maybeSleep()

	proj.Apply([]events.Event{events.NewError(events.ErrorCodeUnknown, "file not found: config.yaml", nil)})
	maybeSleep()

	// Round 2
	t2 := "I encountered an error reading that file. Let me try an alternative approach using find to locate config files."
	proj.Apply([]events.Event{events.NewAssistantChunk(t2, usage.addChunk(len(t2)))})
	maybeSleep()

	proj.Apply([]events.Event{events.NewToolCallStart("corr-004", "Find files", "find . -type f -name '*config*'")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-004", "Find files", "", 89*time.Millisecond, "Found 3 files", map[string]int{"files": 3}, true)})
	maybeSleep()

	// Round 3
	t3 := "I found several config-related files. Let me check the .monke.yaml.example file instead."
	proj.Apply([]events.Event{events.NewAssistantChunk(t3, usage.addChunk(len(t3)))})
	maybeSleep()

	// Turn end
	proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonEndTurn)})
}

func seedEventsComplex(proj projector.Projector) {
	usage := &usageTracker{}

	// Turn begin
	proj.Apply([]events.Event{events.NewTurnBegin()})
	maybeSleep()

	// Round 1: examine implementation
	text0 := "Can you refactor the StreamWithToolExecution function in internal/agent/agent.go? I think it could be cleaner."
	proj.Apply([]events.Event{events.NewUserText(text0)})
	maybeSleep()

	text1 := "I'll help you refactor that function. Let me first examine the current implementation."
	proj.Apply([]events.Event{events.NewAssistantChunk(text1, usage.addChunk(len(text1)))})
	maybeSleep()

	// Run a command
	proj.Apply([]events.Event{events.NewToolCallStart("corr-005.0", "Run command", "ls -lah")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-005.0", "Run command", "drwxrwxr-x   4 4.0K Oct 15 10:22 cmd\n-rw-rw-r--   1 6.5K Oct  7 20:49 copilot-debug.el\n-rw-rw-r--   1 3.5K Oct 19 10:23 EMACS.md\n-rw-rw-r--   1   53 Sep 25 15:30 .env\n-rw-rw-r--   1   18 Sep 25 23:59 .env.example", 38*time.Millisecond, "", map[string]int{"lines": 50}, true)})
	maybeSleep()

	// Read the file with line window
	proj.Apply([]events.Event{events.NewToolCallStart("corr-005", "Read file", "sed -n '100,150p' internal/agent/agent.go")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-005", "Read file", "", 38*time.Millisecond, "Read 50 lines from internal/agent/agent.go (window around line 125)", map[string]int{"lines": 50}, true)})
	maybeSleep()

	// Round 2: analyze and search
	text2 := "I can see the function has some complexity. Let me search for similar patterns in the codebase."
	proj.Apply([]events.Event{events.NewAssistantChunk(text2, usage.addChunk(len(text2)))})
	maybeSleep()

	// Search for patterns with GREP_REPO
	proj.Apply([]events.Event{events.NewToolCallStart("corr-006.1", "Grep repository", "rg -n --color never -i -m 1000 -- func.*StreamWithToolExecution internal/")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-006.1", "Grep repository", "", 156*time.Millisecond, "Found 3 matches", map[string]int{"matches": 3}, true)})
	maybeSleep()

	proj.Apply([]events.Event{events.NewToolCallStart("corr-006.2", "Find files", "find internal/agent -type f -name *.go")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-006.2", "Find files", "", 67*time.Millisecond, "Found 6 files", map[string]int{"files": 6}, true)})
	maybeSleep()

	// Round 3: list files
	text3 := "Let me also check if there are files under pkg."
	proj.Apply([]events.Event{events.NewAssistantChunk(text3, usage.addChunk(len(text3)))})
	maybeSleep()

	proj.Apply([]events.Event{events.NewToolCallStart("corr-007", "Find files", "find pkg -type f -name *.go")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-007", "Find files", "", 67*time.Millisecond, "Found 6 files", map[string]int{"files": 6}, true)})
	maybeSleep()

	// Round 4: propose refactoring (chunked response)
	text4a := "Based on the analysis, here's my refactoring proposal:\n\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text4a, usage.addChunk(len(text4a)))})
	maybeSleep()

	text4b := "```go\n// Extract the event forwarding into a separate method\nfunc (s *session) forwardEvents(stream *agent.Stream) {\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text4b, usage.addChunk(len(text4b)))})
	maybeSleep()

	text4c := "    for ev := range stream.C {\n        select {\n        case s.events <- ev:\n        case <-s.ctx.Done():\n            return\n        }\n    }\n}\n```\n\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text4c, usage.addChunk(len(text4c)))})
	maybeSleep()

	text4d := "This will improve:\n1. Code readability - clearer separation of concerns\n2. Testability - easier to mock and test event forwarding\n3. Maintainability - isolated logic is easier to modify\n\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text4d, usage.addChunk(len(text4d)))})
	maybeSleep()

	text4e := "Would you like me to apply these changes?"
	proj.Apply([]events.Event{events.NewAssistantChunk(text4e, usage.addChunk(len(text4e)))})
	maybeSleep()

	// Turn end
	proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonEndTurn)})
}

func seedEventsDefault(proj projector.Projector) {
	usage := &usageTracker{}

	// Turn begin
	proj.Apply([]events.Event{events.NewTurnBegin()})
	maybeSleep()

	// Round 1: initial listing
	text0 := "What's the structure of this codebase? Can you give me an overview of how it's organized?"
	proj.Apply([]events.Event{events.NewUserText(text0)})
	maybeSleep()

	text1 := "I'll help you analyze the codebase structure. Let me start by exploring the directory layout."
	proj.Apply([]events.Event{events.NewAssistantChunk(text1, usage.addChunk(len(text1)))})
	maybeSleep()

	// Tool execution: LIST_DIR
	proj.Apply([]events.Event{events.NewToolCallStart("corr-001", "List directory", "ls -la .")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-001", "List directory", "", 125*time.Millisecond, "Listed 15 entries", map[string]int{"entries": 15}, true)})
	maybeSleep()

	// Round 2: assistant describes and reads config (chunked)
	text2a := "I found the following structure:\n\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text2a, usage.addChunk(len(text2a)))})
	maybeSleep()

	text2b := "```\ndrwxr-xr-x 2048 cmd/\ndrwxr-xr-x 4096 internal/\ndrwxr-xr-x 1024 pkg/\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text2b, usage.addChunk(len(text2b)))})
	maybeSleep()

	text2c := "-rw-r--r-- 1543 go.mod\n-rw-r--r-- 8234 go.sum\n-rw-r--r-- 1089 LICENSE\n-rw-r--r-- 2341 README.md\n```\n\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text2c, usage.addChunk(len(text2c)))})
	maybeSleep()

	text2d := "Let me read the main configuration file to understand the project better."
	proj.Apply([]events.Event{events.NewAssistantChunk(text2d, usage.addChunk(len(text2d)))})
	maybeSleep()

	// Another tool execution: READ_FILE
	proj.Apply([]events.Event{events.NewToolCallStart("corr-002", "Read file", "head -c 32768 go.mod")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-002", "Read file", "", 45*time.Millisecond, "Read 18 lines from go.mod", map[string]int{"lines": 18}, true)})
	maybeSleep()

	// Round 3: final assistant response (chunked)
	text3a := "Based on the codebase analysis:\n\n**Project Structure:**\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text3a, usage.addChunk(len(text3a)))})
	maybeSleep()

	text3b := "- This is a Go-based AI agent system called Monke\n- Uses a client-server architecture with protocol-based communication\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text3b, usage.addChunk(len(text3b)))})
	maybeSleep()

	text3c := "- Implements a TUI (Terminal User Interface) using Bubble Tea\n- Core components are well-separated:\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text3c, usage.addChunk(len(text3c)))})
	maybeSleep()

	text3d := "  - `internal/core`: Engine and session management\n  - `internal/agent`: Agent logic and tool execution\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text3d, usage.addChunk(len(text3d)))})
	maybeSleep()

	text3e := "  - `pkg/protocol`: Communication protocol\n  - `internal/tui`: User interface\n\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text3e, usage.addChunk(len(text3e)))})
	maybeSleep()

	text3f := "**Key Features:**\n- Tool execution with authorization flow\n- Streaming responses\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text3f, usage.addChunk(len(text3f)))})
	maybeSleep()

	text3g := "- Token usage tracking\n- Workspace sandboxing\n\n"
	proj.Apply([]events.Event{events.NewAssistantChunk(text3g, usage.addChunk(len(text3g)))})
	maybeSleep()

	text3h := "The architecture allows for multiple client types (TUI, CLI, web) to connect to a single daemon."
	proj.Apply([]events.Event{events.NewAssistantChunk(text3h, usage.addChunk(len(text3h)))})
	maybeSleep()

	// Turn end
	proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonEndTurn)})
}

// seedEventsTwoTurns simulates two consecutive turns in one session.
func seedEventsTwoTurns(proj projector.Projector) {
	usage := &usageTracker{}

	// Turn 1
	proj.Apply([]events.Event{events.NewTurnBegin()})
	maybeSleep()

	u1 := "List the top-level directories and describe their purpose."
	proj.Apply([]events.Event{events.NewUserText(u1)})
	maybeSleep()

	a1 := "I'll explore the repository to get an overview."
	proj.Apply([]events.Event{events.NewAssistantChunk(a1, usage.addChunk(len(a1)))})
	maybeSleep()

	proj.Apply([]events.Event{events.NewToolCallStart("corr-t1-001", "List directory", "ls -la .")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-t1-001", "List directory", "", 95*time.Millisecond, "Listed 12 entries", map[string]int{"entries": 12}, true)})
	maybeSleep()

	a1b := "Found cmd/, internal/, and pkg/. I'll summarize their roles next."
	proj.Apply([]events.Event{events.NewAssistantChunk(a1b, usage.addChunk(len(a1b)))})
	maybeSleep()

	proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonEndTurn)})

	// Turn 2
	proj.Apply([]events.Event{events.NewTurnBegin()})
	maybeSleep()

	u2 := "Open the go.mod file and tell me the module name."
	proj.Apply([]events.Event{events.NewUserText(u2)})
	maybeSleep()

	a2 := "Let me read go.mod to find the module path."
	proj.Apply([]events.Event{events.NewAssistantChunk(a2, usage.addChunk(len(a2)))})
	maybeSleep()

	proj.Apply([]events.Event{events.NewToolCallStart("corr-t2-001", "Read file", "head -c 32768 go.mod")})
	maybeSleep()
	proj.Apply([]events.Event{events.NewToolResult("corr-t2-001", "Read file", "", 41*time.Millisecond, "Read 18 lines from go.mod", map[string]int{"lines": 18}, true)})
	maybeSleep()

	a2b := "The module appears to be named 'github.com/midsbie/monke'."
	proj.Apply([]events.Event{events.NewAssistantChunk(a2b, usage.addChunk(len(a2b)))})
	maybeSleep()

	proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonEndTurn)})
}
