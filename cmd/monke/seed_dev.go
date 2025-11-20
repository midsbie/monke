//go:build !release

package main

import (
	"log/slog"
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/types"
)

var seededEvents = map[string]func(TranscriptModel){
	"error":    seedEventsWithError,
	"minimal":  seedEventsMinimal,
	"complex":  seedEventsComplex,
	"default":  seedEventsDefault,
	"twoturns": seedEventsTwoTurns,
	"markdown": seedEventsMarkdown,
	"think":    seedEventsThink,
}

// initSeedEvents checks for seed mode and sends events if configured
// Only available in development builds
func (app *App) initSeedEvents(projr TranscriptModel) {
	if seedMode := os.Getenv("MONKE_SEED_EVENTS"); seedMode != "" {
		go app.sendSeedEvents(seedMode, projr)
	}
}

// sendSeedEvents sends development seed events to populate the TUI
func (app *App) sendSeedEvents(mode string, proj TranscriptModel) {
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

// apply is a small helper to adapt seed calls to the transcript model API.
func apply(m TranscriptModel, ev events.Event) { m.Apply(ev) }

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

func seedEventsMinimal(proj TranscriptModel) {
	usage := &usageTracker{}

	// Turn begin
	apply(proj, events.NewTurnBegin())
	maybeSleep()

	// Turn 1, Round 1
	t0 := "Hello there!"
	apply(proj, events.NewUserText(t0))
	maybeSleep()

	t1 := "Hello! I'm ready to help you with your code. What would you like to work on?"
	apply(proj, events.NewAssistantChunk(t1, usage.addChunk(len(t1))))
	maybeSleep()

	// Turn end
	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))
	// proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonCancelled)})
	// proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonError)})
	// proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonMaxTurnExceeded)})
	// proj.Apply([]events.Event{events.NewTurnEnd(types.StopReasonUnknown)})
}

func seedEventsWithError(proj TranscriptModel) {
	usage := &usageTracker{}

	// Turn begin
	apply(proj, events.NewTurnBegin())
	maybeSleep()

	// Round 1
	t0 := "Review the contents of the `not_existent.yaml` configuration file."
	apply(proj, events.NewUserText(t0))
	maybeSleep()

	t1 := "Let me try to read that configuration file."
	apply(proj, events.NewAssistantChunk(t1, usage.addChunk(len(t1))))
	maybeSleep()

	apply(proj, events.NewToolCallStart("corr-003", "Read file", "head -c 32768 config.yaml"))
	maybeSleep()

	// Simple system error with only summary (no detail/context)
	apply(proj, events.NewError(
		events.ErrorCodeUnknown,
		events.ErrorSourceSystem,
		"file not found: config.yaml",
		"",
		nil,
	))
	maybeSleep()

	// Round 2
	t2 := "I encountered an error reading that file. Let me try an alternative approach using find to locate config files."
	apply(proj, events.NewAssistantChunk(t2, usage.addChunk(len(t2))))
	maybeSleep()

	apply(proj, events.NewToolCallStart("corr-004", "Find files", "find . -type f -name '*config*'"))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-004", "Find files", "", 89*time.Millisecond, "Found 3 files", map[string]int{"files": 3}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	// Round 3
	t3 := "I found several config-related files. Let me check the .monke.yaml.example file instead."
	apply(proj, events.NewAssistantChunk(t3, usage.addChunk(len(t3))))
	maybeSleep()

	// Additional error variations to exercise the TUI error renderer.

	// Model error with detail and rich context (simulating a provider 400).
	apply(proj, events.NewError(
		events.ErrorCodeModelGenerationFailed,
		events.ErrorSourceModel,
		"The model failed to generate a response.",
		"The provider rejected the request due to an invalid tool message sequence.",
		map[string]string{
			"provider":         "openai",
			"model":            "gpt-4.1",
			"http_status":      "400",
			"provider_message": "Messages with role 'tool' must be a response to a preceding message with 'tool_calls'.",
		},
	))
	maybeSleep()

	// Tool error with context about the failing tool.
	apply(proj, events.NewError(
		events.ErrorCodeUnknown,
		events.ErrorSourceTool,
		"Tool READ_FILE failed.",
		"The READ_FILE tool encountered a permissions error while accessing the workspace.",
		map[string]string{
			"tool_name":    "READ_FILE",
			"tool_call_id": "corr-tool-001",
			"exit_code":    "1",
		},
	))
	maybeSleep()

	// Agent error representing an internal invariant violation.
	apply(proj, events.NewError(
		events.ErrorCodeUnknown,
		events.ErrorSourceAgent,
		"Agent consistency check failed.",
		"Validator detected an incomplete previous tool call that was repaired.",
		map[string]string{
			"tool_name":    "THINK",
			"tool_call_id": "call_debug_123",
		},
	))
	maybeSleep()

	// Upstream error from ACP or transport.
	apply(proj, events.NewError(
		events.ErrorCodeUnknown,
		events.ErrorSourceUpstream,
		"Upstream ACP transport error.",
		"The ACP server responded with a protocol error while streaming events.",
		map[string]string{
			"upstream_code": "protocol_violation",
		},
	))
	maybeSleep()

	// User error demonstrating a user-originated problem with guidance.
	apply(proj, events.NewError(
		events.ErrorCodeUnknown,
		events.ErrorSourceUser,
		"Invalid command: /foobarbaz",
		"Type /help for a list of supported commands.",
		nil,
	))
	maybeSleep()

	// Turn end
	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))
}

func seedEventsComplex(proj TranscriptModel) {
	usage := &usageTracker{}

	// Turn begin
	apply(proj, events.NewTurnBegin())
	maybeSleep()

	// Round 1: examine implementation
	text0 := "Can you refactor the StreamWithToolExecution function in internal/agent/agent.go? I think it could be cleaner."
	apply(proj, events.NewUserText(text0))
	maybeSleep()

	text1 := "I'll help you refactor that function. Let me first examine the current implementation."
	apply(proj, events.NewAssistantChunk(text1, usage.addChunk(len(text1))))
	maybeSleep()

	// Run a command
	apply(proj, events.NewToolCallStart("corr-005.0", "Run command", "ls -lah"))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-005.0", "Run command", "drwxrwxr-x   4 4.0K Oct 15 10:22 cmd\n-rw-rw-r--   1 6.5K Oct  7 20:49 copilot-debug.el\n-rw-rw-r--   1 3.5K Oct 19 10:23 EMACS.md\n-rw-rw-r--   1   53 Sep 25 15:30 .env\n-rw-rw-r--   1   18 Sep 25 23:59 .env.example", 38*time.Millisecond, "", map[string]int{"lines": 50}, types.ContentFormatPlain, true, types.ToolDisplayFull))
	maybeSleep()

	// Read the file with line window
	apply(proj, events.NewToolCallStart("corr-005", "Read file", "sed -n '100,150p' internal/agent/agent.go"))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-005", "Read file", "", 38*time.Millisecond, "Read 50 lines from internal/agent/agent.go (window around line 125)", map[string]int{"lines": 50}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	// Round 2: analyze and search
	text2 := "I can see the function has some complexity. Let me search for similar patterns in the codebase."
	apply(proj, events.NewAssistantChunk(text2, usage.addChunk(len(text2))))
	maybeSleep()

	// Search for patterns with GREP_REPO
	apply(proj, events.NewToolCallStart("corr-006.1", "Grep repository", "rg -n --color never -i -m 1000 -- func.*StreamWithToolExecution internal/"))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-006.1", "Grep repository", "", 156*time.Millisecond, "Found 3 matches", map[string]int{"matches": 3}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	apply(proj, events.NewToolCallStart("corr-006.2", "Find files", "find internal/agent -type f -name *.go"))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-006.2", "Find files", "", 67*time.Millisecond, "Found 6 files", map[string]int{"files": 6}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	// Round 3: list files
	text3 := "Let me also check if there are files under pkg."
	apply(proj, events.NewAssistantChunk(text3, usage.addChunk(len(text3))))
	maybeSleep()

	apply(proj, events.NewToolCallStart("corr-007", "Find files", "find pkg -type f -name *.go"))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-007", "Find files", "", 67*time.Millisecond, "Found 6 files", map[string]int{"files": 6}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	// Round 4: propose refactoring (chunked response)
	text4a := "Based on the analysis, here's my refactoring proposal:\n\n"
	apply(proj, events.NewAssistantChunk(text4a, usage.addChunk(len(text4a))))
	maybeSleep()

	text4b := "```go\n// Extract the event forwarding into a separate method\nfunc (s *session) forwardEvents(stream *agent.Stream) {\n"
	apply(proj, events.NewAssistantChunk(text4b, usage.addChunk(len(text4b))))
	maybeSleep()

	text4c := "    for ev := range stream.C {\n        select {\n        case s.events <- ev:\n        case <-s.ctx.Done():\n            return\n        }\n    }\n}\n```\n\n"
	apply(proj, events.NewAssistantChunk(text4c, usage.addChunk(len(text4c))))
	maybeSleep()

	text4d := "This will improve:\n1. Code readability - clearer separation of concerns\n2. Testability - easier to mock and test event forwarding\n3. Maintainability - isolated logic is easier to modify\n\n"
	apply(proj, events.NewAssistantChunk(text4d, usage.addChunk(len(text4d))))
	maybeSleep()

	text4e := "Would you like me to apply these changes?"
	apply(proj, events.NewAssistantChunk(text4e, usage.addChunk(len(text4e))))
	maybeSleep()

	// Turn end
	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))
}

func seedEventsDefault(proj TranscriptModel) {
	usage := &usageTracker{}

	// Turn begin
	apply(proj, events.NewTurnBegin())
	maybeSleep()

	// Round 1: initial listing
	text0 := "What's the structure of this codebase? Can you give me an overview of how it's organized?"
	apply(proj, events.NewUserText(text0))
	maybeSleep()

	text1 := "I'll help you analyze the codebase structure. Let me start by exploring the directory layout."
	apply(proj, events.NewAssistantChunk(text1, usage.addChunk(len(text1))))
	maybeSleep()

	// Tool execution: LIST_DIR
	apply(proj, events.NewToolCallStart("corr-001", "List directory", "ls -la ."))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-001", "List directory", "", 125*time.Millisecond, "Listed 15 entries", map[string]int{"entries": 15}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	// Round 2: assistant describes and reads config (chunked)
	text2a := "I found the following structure:\n\n"
	apply(proj, events.NewAssistantChunk(text2a, usage.addChunk(len(text2a))))
	maybeSleep()

	text2b := "```\ndrwxr-xr-x 2048 cmd/\ndrwxr-xr-x 4096 internal/\ndrwxr-xr-x 1024 pkg/\n"
	apply(proj, events.NewAssistantChunk(text2b, usage.addChunk(len(text2b))))
	maybeSleep()

	text2c := "-rw-r--r-- 1543 go.mod\n-rw-r--r-- 8234 go.sum\n-rw-r--r-- 1089 LICENSE\n-rw-r--r-- 2341 README.md\n```\n\n"
	apply(proj, events.NewAssistantChunk(text2c, usage.addChunk(len(text2c))))
	maybeSleep()

	text2d := "Let me read the main configuration file to understand the project better."
	apply(proj, events.NewAssistantChunk(text2d, usage.addChunk(len(text2d))))
	maybeSleep()

	// Another tool execution: READ_FILE
	apply(proj, events.NewToolCallStart("corr-002", "Read file", "head -c 32768 go.mod"))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-002", "Read file", "", 45*time.Millisecond, "Read 18 lines from go.mod", map[string]int{"lines": 18}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	// Round 3: final assistant response (chunked)
	text3a := "Based on the codebase analysis:\n\n**Project Structure:**\n"
	apply(proj, events.NewAssistantChunk(text3a, usage.addChunk(len(text3a))))
	maybeSleep()

	text3b := "- This is a Go-based AI agent system called Monke\n- Uses a client-server architecture with protocol-based communication\n"
	apply(proj, events.NewAssistantChunk(text3b, usage.addChunk(len(text3b))))
	maybeSleep()

	text3c := "- Implements a TUI (Terminal User Interface) using Bubble Tea\n- Core components are well-separated:\n"
	apply(proj, events.NewAssistantChunk(text3c, usage.addChunk(len(text3c))))
	maybeSleep()

	text3d := "  - `internal/core`: Engine and session management\n  - `internal/agent`: Agent logic and tool execution\n"
	apply(proj, events.NewAssistantChunk(text3d, usage.addChunk(len(text3d))))
	maybeSleep()

	text3e := "  - `pkg/protocol`: Communication protocol\n  - `internal/tui`: User interface\n\n"
	apply(proj, events.NewAssistantChunk(text3e, usage.addChunk(len(text3e))))
	maybeSleep()

	text3f := "**Key Features:**\n- Tool execution with authorization flow\n- Streaming responses\n"
	apply(proj, events.NewAssistantChunk(text3f, usage.addChunk(len(text3f))))
	maybeSleep()

	text3g := "- Token usage tracking\n- Workspace sandboxing\n\n"
	apply(proj, events.NewAssistantChunk(text3g, usage.addChunk(len(text3g))))
	maybeSleep()

	text3h := "The architecture allows for multiple client types (TUI, CLI, web) to connect to a single daemon."
	apply(proj, events.NewAssistantChunk(text3h, usage.addChunk(len(text3h))))
	maybeSleep()

	// Turn end
	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))
}

// seedEventsThink demonstrates a turn where the agent uses the THINK tool
// to perform structured reasoning with markdown output.
func seedEventsThink(proj TranscriptModel) {
	usage := &usageTracker{}

	// Turn begin
	apply(proj, events.NewTurnBegin())
	maybeSleep()

	// Round 1: user asks for a complex plan.
	u1 := "Please design a step-by-step plan to migrate this codebase to use a dedicated reasoning model for complex tasks. Use the THINK tool if it helps."
	apply(proj, events.NewUserText(u1))
	maybeSleep()

	a1 := "This is a complex architectural question. I'll use the THINK tool to reason through the migration plan before I propose concrete steps."
	apply(proj, events.NewAssistantChunk(a1, usage.addChunk(len(a1))))
	maybeSleep()

	// THINK tool call start
	p := strings.Join([]string{
		"I'd like your **best** plan for introducing a dedicated reasoning model into this codebase.",
		"",
		"### Requirements",
		"- Use a separate reasoning model for complex, multi-step tasks.",
		"- Keep the existing agent responsible for tool calling and transcript management.",
		"- Minimize invasive changes to the TUI and adapters.",
		"",
		"### Considerations",
		"- Where should configuration for the reasoning model live?",
		"- How will THINK receive the full conversation context?",
		"- How should token usage from THINK be tracked and surfaced in the UI?",
		"",
		"Please:",
		"1. Use the `THINK` tool to analyze the problem in depth.",
		"2. Return a clear, step-by-step migration plan with headings and bullet lists.",
	}, "\n")
	p = "Use THINK to analyze how to introduce a dedicated reasoning model for complex tasks, including configuration, wiring, and safety considerations."
	apply(proj, events.NewToolCallStart("corr-think-001", "Think", p))
	maybeSleep()

	// THINK tool result with markdown output and ContentFormatMarkdown.
	thinkOutput := strings.Join([]string{
		"# Reasoning plan for THINK integration",
		"",
		"## Goals",
		"- Introduce a dedicated reasoning model for complex tasks.",
		"- Keep the main agent responsible for tool-calling and transcript management.",
		"- Avoid duplicating context assembly logic across tools.",
		"",
		"## Key steps",
		"1. **Configuration:** Add a `reasoning_model` field to defaults and ensure it resolves to a configured model entry.",
		"2. **Model clients:** Instantiate a separate model client for reasoning, or reuse the primary client when appropriate.",
		"3. **THINK tool:** Implement a `ContextualProvider` that receives the full conversation context and a focused prompt.",
		"4. **Context sanitization:** Strip tool-calling metadata and convert tool results into plain user context for the reasoning model.",
		"5. **Token usage accounting:** Fold THINK's token usage into the main turn usage so the UI shows accurate totals.",
		"6. **Rendering:** Mark THINK output as markdown so the TUI renders structured plans and code blocks clearly.",
		"",
		"## Risks and mitigations",
		"- **Risk:** Orphaned tool messages breaking provider invariants.",
		"  - *Mitigation:* Ensure `validateAndRepair` runs only at the start of a round, not before executing current tools.",
		"- **Risk:** Overuse of THINK increasing latency and cost.",
		"  - *Mitigation:* Encourage the agent to invoke THINK only for genuinely complex, multi-step reasoning tasks.",
		"",
		"## Recommendation",
		"Use the THINK tool early in complex tasks to generate a concrete plan, then execute that plan with the regular toolset. This keeps reasoning and acting clearly separated.",
	}, "\n")

	apply(proj, events.NewToolResult(
		"corr-think-001",
		"Think",
		thinkOutput,
		250*time.Millisecond,
		"Generated reasoning model plan for THINK integration",
		map[string]int{"tokens_input": 800, "tokens_output": 250},
		types.ContentFormatMarkdown,
		true,
		types.ToolDisplaySummaryOnly,
	))
	maybeSleep()

	// Assistant follows up using the THINK-generated plan.
	a2 := "Based on the THINK tool's reasoning, I'll now summarize the migration plan and highlight the most important steps for you. "
	apply(proj, events.NewAssistantChunk(a2, usage.addChunk(len(a2))))
	maybeSleep()

	a3 := "In short: configure a separate reasoning model, wire it into the daemon, expose THINK as a context-aware tool that sees the full conversation, and render its markdown output so plans and code blocks are easy to read. Then, reserve THINK for complex planning and analysis tasks."
	apply(proj, events.NewAssistantChunk(a3, usage.addChunk(len(a3))))
	maybeSleep()

	// Turn end
	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))
}

// seedEventsTwoTurns simulates two consecutive turns in one session.
func seedEventsTwoTurns(proj TranscriptModel) {
	usage := &usageTracker{}

	// Turn 1
	apply(proj, events.NewTurnBegin())
	maybeSleep()

	u1 := "List the top-level directories and describe their purpose."
	apply(proj, events.NewUserText(u1))
	maybeSleep()

	a1 := "I'll explore the repository to get an overview."
	apply(proj, events.NewAssistantChunk(a1, usage.addChunk(len(a1))))
	maybeSleep()

	apply(proj, events.NewToolCallStart("corr-t1-001", "List directory", "ls -la ."))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-t1-001", "List directory", "", 95*time.Millisecond, "Listed 12 entries", map[string]int{"entries": 12}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	a1b := "Found cmd/, internal/, and pkg/. I'll summarize their roles next."
	apply(proj, events.NewAssistantChunk(a1b, usage.addChunk(len(a1b))))
	maybeSleep()

	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))

	// Turn 2
	apply(proj, events.NewTurnBegin())
	maybeSleep()

	u2 := "Open the go.mod file and tell me the module name."
	apply(proj, events.NewUserText(u2))
	maybeSleep()

	a2 := "Let me read go.mod to find the module path."
	apply(proj, events.NewAssistantChunk(a2, usage.addChunk(len(a2))))
	maybeSleep()

	apply(proj, events.NewToolCallStart("corr-t2-001", "Read file", "head -c 32768 go.mod"))
	maybeSleep()
	apply(proj, events.NewToolResult("corr-t2-001", "Read file", "", 41*time.Millisecond, "Read 18 lines from go.mod", map[string]int{"lines": 18}, types.ContentFormatPlain, true, types.ToolDisplaySummaryWithSnippet))
	maybeSleep()

	a2b := "The module appears to be named 'github.com/midsbie/monke'."
	apply(proj, events.NewAssistantChunk(a2b, usage.addChunk(len(a2b))))
	maybeSleep()

	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))
}

// seedEventsMarkdown demonstrates comprehensive markdown rendering capabilities.
func seedEventsMarkdown(proj TranscriptModel) {
	usage := &usageTracker{}

	apply(proj, events.NewTurnBegin())
	maybeSleep()

	u1 := "Show me what markdown formatting you support.\n\n" +
		"I can also use **bold**, *italic*, and ***bold italic*** in my prompts!\n\n" +
		"Here's a list of features I'm interested in:\n" +
		"- Headings at multiple levels\n" +
		"- Code blocks with syntax highlighting\n" +
		"- Nested lists\n" +
		"- Links to [external resources](https://example.com)\n\n" +
		"Can you demonstrate all of these?"
	apply(proj, events.NewUserText(u1))
	maybeSleep()

	// Comprehensive markdown showcase
	chunks := []string{
		"# Markdown Rendering Showcase\n\n",
		"Let me demonstrate the full range of markdown formatting capabilities.\n\n",

		"## Text Formatting\n\n",
		"You can use **bold text** for emphasis, *italic text* for subtle emphasis, and ***bold italic*** for maximum impact.\n\n",
		"Additionally, ~~strikethrough~~ is available for marking deprecated or removed content.\n\n",

		"## Headings\n\n",
		"Markdown supports multiple heading levels:\n\n",
		"### Level 3 Heading\n",
		"#### Level 4 Heading\n",
		"##### Level 5 Heading\n",
		"###### Level 6 Heading\n\n",

		"## Code Examples\n\n",
		"Inline code looks like this: `fmt.Println(\"Hello, World!\")` and integrates seamlessly with text.\n\n",

		"Code blocks with syntax highlighting starting with Go:\n\n",
		"```go\n",
		"package main\n\n",
		"import (\n",
		"    \"fmt\"\n",
		"    \"os\"\n",
		")\n\n",
		"// MaxRetries is a constant\n",
		"const MaxRetries = 3\n\n",
		"type Config struct {\n",
		"    Name    string\n",
		"    Timeout int\n",
		"}\n\n",
		"func main() {\n",
		"    // Initialize configuration\n",
		"    cfg := Config{\n",
		"        Name:    \"Monke\",\n",
		"        Timeout: 100,\n",
		"    }\n",
		"    \n",
		"    count := 42\n",
		"    if count > 0 {\n",
		"        fmt.Printf(\"Hello from %s!\\n\", cfg.Name)\n",
		"    }\n",
		"}\n",
		"```\n\n",
		"Python block:\n",
		"```python\n",
		"# Constants\n",
		"MAX_ITERATIONS = 100\n\n",
		"class Calculator:\n",
		"    \"\"\"Simple calculator class.\"\"\"\n",
		"    \n",
		"    def __init__(self, precision=2):\n",
		"        self.precision = precision\n",
		"    \n",
		"    def add(self, a: int, b: int) -> int:\n",
		"        \"\"\"Add two numbers.\"\"\"\n",
		"        return a + b\n\n",
		"def fibonacci(n):\n",
		"    \"\"\"Generate Fibonacci sequence.\"\"\"\n",
		"    a, b = 0, 1\n",
		"    for i in range(n):\n",
		"        yield a\n",
		"        a, b = b, a + b\n\n",
		"if __name__ == '__main__':\n",
		"    calc = Calculator()\n",
		"    result = calc.add(10, 32)\n",
		"    print(f\"Result: {result}\")\n",
		"```\n\n",

		"## Lists\n\n",
		"### Unordered Lists\n\n",
		"- First item with a simple point\n",
		"- Second item with more detail\n",
		"- Third item that continues the flow\n\n",

		"### Ordered Lists\n\n",
		"1. Initialize the project structure\n",
		"2. Configure the build system\n",
		"3. Implement core functionality\n",
		"4. Write comprehensive tests\n",
		"5. Deploy to production\n\n",

		"### Nested Lists\n\n",
		"- Top-level category\n",
		"  - Nested item one\n",
		"  - Nested item two\n",
		"    - Deeply nested item\n",
		"- Another top-level item\n",
		"  - With its own nested content\n\n",

		"## Links and References\n\n",
		"You can create [inline links](https://github.com/charmbracelet/glamour) to external resources.\n\n",

		"## Paragraphs\n\n",
		"This is the first paragraph. It contains multiple sentences that flow together as a cohesive unit of text. Paragraphs are separated by blank lines in markdown.\n\n",
		"This is a second consecutive paragraph. Notice how there's visual separation between this and the previous paragraph, making the content easier to read and digest.\n\n",
		"A third paragraph continues the flow. Multiple paragraphs allow you to organize complex thoughts and maintain readability in longer responses.\n\n",

		"## Mixed Content\n\n",
		"Here's a realistic example combining multiple elements:\n\n",
		"**Task**: Refactor the authentication module\n\n",
		"**Steps**:\n",
		"1. Review current implementation in `internal/auth/handler.go`\n",
		"2. Extract the validation logic:\n",
		"    - Create `validateToken()` helper\n",
		"    - Implement `refreshSession()` method\n",
		"3. Add unit tests for edge cases\n",
		"4. Update the API documentation\n\n",

		"**Expected outcome**: Cleaner separation of concerns, improved testability, and *better maintainability* for the authentication layer.\n\n",

		"This comprehensive markdown support ensures your terminal output remains readable, well-structured, and professional!",
	}

	for _, chunk := range chunks {
		apply(proj, events.NewAssistantChunk(chunk, usage.addChunk(len(chunk))))
		maybeSleep()
	}

	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))

	// Second turn: user follow-up with more markdown
	apply(proj, events.NewTurnBegin())
	maybeSleep()

	u2 := "Thanks! That's impressive. A few follow-up questions:\n\n" +
		"1. Does ~~strikethrough~~ work properly?\n" +
		"2. Can I mix **bold with `inline code`** in the same phrase?\n" +
		"3. What about code blocks?\n\n" +
		"Here's an example I want to test:\n\n" +
		"```go\n" +
		"func formatMarkdown(text string) string {\n" +
		"    // Process the text\n" +
		"    return glamour.Render(text)\n" +
		"}\n" +
		"```\n\n" +
		"Does this render with proper syntax highlighting?"
	apply(proj, events.NewUserText(u2))
	maybeSleep()

	// Short assistant response
	a2 := "One hopes all of those features work correctly:\n\n" +
		"1. ~~Strikethrough~~ renders with crossed-out text\n" +
		"2. **Bold with `inline code`** works seamlessly\n" +
		"3. Code blocks render with full syntax highlighting\n\n" +
		"Your Go example hopefully displays beautifully with proper token colors for keywords, strings, and comments!"
	apply(proj, events.NewAssistantChunk(a2, usage.addChunk(len(a2))))
	maybeSleep()

	apply(proj, events.NewTurnEnd(types.StopReasonEndTurn))
}
