package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/midsbie/monke/internal/workspace"
)

func TestLoadCustomCommands(t *testing.T) {
	tmpDir := t.TempDir()
	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	// Create .monke/commands directory
	commandsDir := filepath.Join(tmpDir, ".monke", "commands")
	if err := os.MkdirAll(commandsDir, 0755); err != nil {
		t.Fatalf("failed to create commands directory: %v", err)
	}

	// Create a test command file
	cmdFile := filepath.Join(commandsDir, "commit.md")
	cmdContent := `---
description: Generate commit message
aliases: [c, ci]
---
Please generate a conventional commit message for the current changes.`

	if err := os.WriteFile(cmdFile, []byte(cmdContent), 0644); err != nil {
		t.Fatalf("failed to write command file: %v", err)
	}

	// Load custom commands
	commands, err := LoadCustomCommands(ws)
	if err != nil {
		t.Fatalf("LoadCustomCommands failed: %v", err)
	}

	if len(commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(commands))
	}

	cmd := commands[0]
	if cmd.Name != "commit" {
		t.Errorf("expected name 'commit', got %q", cmd.Name)
	}

	if cmd.Description != "Generate commit message" {
		t.Errorf("expected description 'Generate commit message', got %q", cmd.Description)
	}

	if len(cmd.Aliases) != 2 {
		t.Fatalf("expected 2 aliases, got %d", len(cmd.Aliases))
	}

	if cmd.Aliases[0] != "c" || cmd.Aliases[1] != "ci" {
		t.Errorf("expected aliases [c, ci], got %v", cmd.Aliases)
	}

	expectedPrompt := "Please generate a conventional commit message for the current changes."
	if cmd.Prompt != expectedPrompt {
		t.Errorf("expected prompt %q, got %q", expectedPrompt, cmd.Prompt)
	}
}

func TestLoadCustomCommandsNoDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	// Don't create .monke/commands directory
	commands, err := LoadCustomCommands(ws)
	if err != nil {
		t.Fatalf("LoadCustomCommands should not error when directory doesn't exist: %v", err)
	}

	if len(commands) != 0 {
		t.Errorf("expected 0 commands when directory doesn't exist, got %d", len(commands))
	}
}

func TestLoadCustomCommandsNilWorkspace(t *testing.T) {
	commands, err := LoadCustomCommands(nil)
	if err != nil {
		t.Fatalf("LoadCustomCommands should not error with nil workspace: %v", err)
	}

	if commands != nil {
		t.Errorf("expected nil commands with nil workspace, got %v", commands)
	}
}

func TestLoadCustomCommandsIgnoresNonMarkdown(t *testing.T) {
	tmpDir := t.TempDir()
	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	commandsDir := filepath.Join(tmpDir, ".monke", "commands")
	if err := os.MkdirAll(commandsDir, 0755); err != nil {
		t.Fatalf("failed to create commands directory: %v", err)
	}

	// Create a non-markdown file
	txtFile := filepath.Join(commandsDir, "readme.txt")
	if err := os.WriteFile(txtFile, []byte("This should be ignored"), 0644); err != nil {
		t.Fatalf("failed to write txt file: %v", err)
	}

	// Create a valid markdown file
	mdFile := filepath.Join(commandsDir, "test.md")
	if err := os.WriteFile(mdFile, []byte("---\ndescription: Test\n---\nPrompt"), 0644); err != nil {
		t.Fatalf("failed to write md file: %v", err)
	}

	commands, err := LoadCustomCommands(ws)
	if err != nil {
		t.Fatalf("LoadCustomCommands failed: %v", err)
	}

	if len(commands) != 1 {
		t.Errorf("expected 1 command (only .md files), got %d", len(commands))
	}
}

func TestSplitFrontMatter(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantDesc    string
		wantAliases []string
		wantPrompt  string
		wantErr     bool
	}{
		{
			name: "valid front matter",
			input: `---
description: Test command
aliases: [t, test]
---
This is the prompt`,
			wantDesc:    "Test command",
			wantAliases: []string{"t", "test"},
			wantPrompt:  "This is the prompt",
			wantErr:     false,
		},
		{
			name:        "no front matter",
			input:       "Just a plain prompt",
			wantDesc:    "",
			wantAliases: nil,
			wantPrompt:  "Just a plain prompt",
			wantErr:     false,
		},
		{
			name: "front matter without aliases",
			input: `---
description: Simple command
---
Prompt text`,
			wantDesc:    "Simple command",
			wantAliases: nil,
			wantPrompt:  "Prompt text",
			wantErr:     false,
		},
		{
			name: "unclosed front matter",
			input: `---
description: Test
Prompt text`,
			wantDesc:    "",
			wantAliases: nil,
			wantPrompt:  "",
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, prompt, err := splitFrontMatter([]byte(tt.input))

			if (err != nil) != tt.wantErr {
				t.Errorf("splitFrontMatter() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if err != nil {
				return
			}

			if fm.Description != tt.wantDesc {
				t.Errorf("description = %q, want %q", fm.Description, tt.wantDesc)
			}

			if len(fm.Aliases) != len(tt.wantAliases) {
				t.Errorf("aliases length = %d, want %d", len(fm.Aliases), len(tt.wantAliases))
			} else {
				for i := range fm.Aliases {
					if fm.Aliases[i] != tt.wantAliases[i] {
						t.Errorf("alias[%d] = %q, want %q", i, fm.Aliases[i], tt.wantAliases[i])
					}
				}
			}

			if prompt != tt.wantPrompt {
				t.Errorf("prompt = %q, want %q", prompt, tt.wantPrompt)
			}
		})
	}
}
