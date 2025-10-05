//go:build !release

package stdio

// SeedEvents returns a comprehensive set of example events for development/testing
// This helps with UI development by pre-populating the interface with various event types
func SeedEvents() []ClientEvent {
	return []ClientEvent{
		// Initial user message implied in conversation
		AssistantChunkEvent{
			Text: "I'll help you analyze the codebase structure. Let me start by exploring the directory layout.",
		},
		AssistantDoneEvent{},
		UsageEvent{
			In:     150,
			Out:    45,
			Cached: 0,
		},

		// Tool execution: LIST_DIR
		ToolStartEvent{
			CorrID:  "corr-001",
			Name:    "List directory",
			Preview: "ls -la .",
		},
		ToolEndEvent{
			CorrID:  "corr-001",
			Name:    "List directory",
			Summary: "Listed 15 entries",
			Ms:      125,
			Metrics: map[string]int{
				"entries": 15,
			},
		},

		// Assistant response after tool
		AssistantChunkEvent{
			Text: "I found the following structure:\n\n" +
				"```\n" +
				"drwxr-xr-x 2048 cmd/\n" +
				"drwxr-xr-x 4096 internal/\n" +
				"drwxr-xr-x 1024 pkg/\n" +
				"-rw-r--r-- 1543 go.mod\n" +
				"-rw-r--r-- 8234 go.sum\n" +
				"-rw-r--r-- 1089 LICENSE\n" +
				"-rw-r--r-- 2341 README.md\n" +
				"```\n\n" +
				"Let me read the main configuration file to understand the project better.",
		},
		AssistantDoneEvent{},
		UsageEvent{
			In:     300,
			Out:    120,
			Cached: 150,
		},

		// Another tool execution: READ_FILE
		ToolStartEvent{
			CorrID:  "corr-002",
			Name:    "Read file",
			Preview: "head -c 32768 go.mod",
		},
		ToolEndEvent{
			CorrID:  "corr-002",
			Name:    "Read file",
			Summary: "Read 18 lines from go.mod",
			Ms:      45,
			Metrics: map[string]int{
				"lines": 18,
			},
		},

		// Final assistant response
		AssistantChunkEvent{
			Text: "Based on the codebase analysis:\n\n" +
				"**Project Structure:**\n" +
				"- This is a Go-based AI agent system called Monke\n" +
				"- Uses a client-server architecture with protocol-based communication\n" +
				"- Implements a TUI (Terminal User Interface) using Bubble Tea\n" +
				"- Core components are well-separated:\n" +
				"  - `internal/core`: Engine and session management\n" +
				"  - `internal/agent`: Agent logic and tool execution\n" +
				"  - `pkg/protocol`: Communication protocol\n" +
				"  - `pkg/tui`: User interface\n\n" +
				"**Key Features:**\n" +
				"- Tool execution with authorization flow\n" +
				"- Streaming responses\n" +
				"- Token usage tracking\n" +
				"- Workspace sandboxing\n\n" +
				"The architecture allows for multiple client types (TUI, CLI, web) to connect to a single daemon.",
		},
		AssistantDoneEvent{},
		UsageEvent{
			In:     500,
			Out:    280,
			Cached: 300,
		},

		// Terminated event
		TerminatedEvent{
			Status: "ok",
		},
	}
}

// SeedEventsWithError returns seed events including a sample error
func SeedEventsWithError() []ClientEvent {
	events := []ClientEvent{
		AssistantChunkEvent{
			Text: "Let me try to read a configuration file that might not exist.",
		},
		AssistantDoneEvent{},

		ToolStartEvent{
			CorrID:  "corr-003",
			Name:    "Read file",
			Preview: "head -c 32768 config.yaml",
		},

		ErrorEvent{
			Err: nil, // Placeholder - will be replaced with actual error
		},

		AssistantChunkEvent{
			Text: "I encountered an error reading that file. Let me try an alternative approach using find to locate config files.",
		},
		AssistantDoneEvent{},

		ToolStartEvent{
			CorrID:  "corr-004",
			Name:    "Find files",
			Preview: "find . -type f -name '*config*'",
		},
		ToolEndEvent{
			CorrID:  "corr-004",
			Name:    "Find files",
			Summary: "Found 3 files",
			Ms:      89,
			Metrics: map[string]int{
				"files": 3,
			},
		},

		AssistantChunkEvent{
			Text: "I found several config-related files. Let me check the .monke.yaml.example file instead.",
		},
		AssistantDoneEvent{},

		TerminatedEvent{
			Status: "ok",
		},
	}
	return events
}

// SeedEventsAuth returns seed events demonstrating the authorization flow
func SeedEventsAuth() []ClientEvent {
	return []ClientEvent{
		AssistantChunkEvent{
			Text: "I'll help you clean up the temporary build files. Let me remove the dist/ directory.",
		},
		AssistantDoneEvent{},
		UsageEvent{
			In:     80,
			Out:    30,
			Cached: 0,
		},

		// Read the file with line window
		ToolStartEvent{
			CorrID:  "corr-005",
			Name:    "Read file",
			Preview: "sed -n '100,150p' internal/agent/agent.go",
		},
		ToolEndEvent{
			CorrID:  "corr-005",
			Name:    "Read file",
			Summary: "Read 50 lines from internal/agent/agent.go (window around line 125)",
			Ms:      38,
			Metrics: map[string]int{
				"lines": 50,
			},
		},

		// Authorization request for potentially destructive operation
		AuthRequestEvent{
			CorrID:  "auth-req-001",
			Name:    "Run command",
			Preview: "rm -rf dist/",
		},

		// Tool executes after user approval
		ToolStartEvent{
			CorrID:  "auth-req-001",
			Name:    "Remove directory",
			Preview: "rm -rf dist/",
		},
	}
}

// SeedEventsMinimal returns a minimal set of events for quick testing
func SeedEventsMinimal() []ClientEvent {
	return []ClientEvent{
		AssistantChunkEvent{
			Text: "Hello! I'm ready to help you with your code. What would you like to work on?",
		},
		AssistantDoneEvent{},
		UsageEvent{
			In:     50,
			Out:    25,
			Cached: 0,
		},
		TerminatedEvent{
			Status: "ok",
		},
	}
}

// SeedEventsComplex returns a complex conversation with multiple tool calls
func SeedEventsComplex() []ClientEvent {
	return []ClientEvent{
		// User asks to refactor code
		AssistantChunkEvent{
			Text: "I'll help you refactor that function. Let me first examine the current implementation.",
		},
		AssistantDoneEvent{},

		// Read the file with line window
		ToolStartEvent{
			CorrID:  "corr-005",
			Name:    "Read file",
			Preview: "sed -n '100,150p' internal/agent/agent.go",
		},
		ToolEndEvent{
			CorrID:  "corr-005",
			Name:    "Read file",
			Summary: "Read 50 lines from internal/agent/agent.go (window around line 125)",
			Ms:      38,
			Metrics: map[string]int{
				"lines": 50,
			},
		},

		// Analyze and suggest changes
		AssistantChunkEvent{
			Text: "I can see the function has some complexity. Let me search for similar patterns in the codebase.",
		},
		AssistantDoneEvent{},

		// Search for patterns with GREP_REPO
		ToolStartEvent{
			CorrID:  "corr-006",
			Name:    "Grep repository",
			Preview: "rg -n --color never -i -m 1000 -- func.*StreamWithToolExecution internal/",
		},
		ToolEndEvent{
			CorrID:  "corr-006",
			Name:    "Grep repository",
			Summary: "Found 3 matches",
			Ms:      156,
			Metrics: map[string]int{
				"matches": 3,
			},
		},

		// Find all Go files in agent directory
		AssistantChunkEvent{
			Text: "Let me also check what other files are in the agent package.",
		},
		AssistantDoneEvent{},

		ToolStartEvent{
			CorrID:  "corr-007",
			Name:    "Find files",
			Preview: "find internal/agent -type f -name *.go",
		},
		ToolEndEvent{
			CorrID:  "corr-007",
			Name:    "Find files",
			Summary: "Found 6 files",
			Ms:      67,
			Metrics: map[string]int{
				"files": 6,
			},
		},

		// Propose refactoring
		AssistantChunkEvent{
			Text: "Based on the analysis, here's my refactoring proposal:\n\n" +
				"```go\n" +
				"// Extract the event forwarding into a separate method\n" +
				"func (s *session) forwardEvents(stream *agent.Stream) {\n" +
				"    for ev := range stream.C {\n" +
				"        select {\n" +
				"        case s.events <- ev:\n" +
				"        case <-s.ctx.Done():\n" +
				"            return\n" +
				"        }\n" +
				"    }\n" +
				"}\n" +
				"```\n\n" +
				"This will improve:\n" +
				"1. Code readability - clearer separation of concerns\n" +
				"2. Testability - easier to mock and test event forwarding\n" +
				"3. Maintainability - isolated logic is easier to modify\n\n" +
				"Would you like me to apply these changes?",
		},
		AssistantDoneEvent{},
		UsageEvent{
			In:     1250,
			Out:    420,
			Cached: 600,
		},

		TerminatedEvent{
			Status: "ok",
		},
	}
}
