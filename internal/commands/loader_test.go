package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/midsbie/monke/internal/workspace"
)

func TestLoadCustomCommands(t *testing.T) {
	tmpDir := t.TempDir()

	// Ensure global commands do not affect this workspace-only test
	userCommandsDirOverride = filepath.Join(tmpDir, "no-global-commands")
	defer func() { userCommandsDirOverride = "" }()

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

func TestLoadCustomCommands_GlobalOnly(t *testing.T) {
	tmpDir := t.TempDir()

	// Workspace with no .monke/commands directory
	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	// Global commands directory override
	globalDir := filepath.Join(tmpDir, "global-commands")
	if err := os.MkdirAll(globalDir, 0o755); err != nil {
		t.Fatalf("failed to create global commands directory: %v", err)
	}

	userCommandsDirOverride = globalDir
	defer func() { userCommandsDirOverride = "" }()

	// Create a global command file
	cmdFile := filepath.Join(globalDir, "review.md")
	cmdContent := `---
description: Global review command
aliases: [r]
---
Please review the current changes.`

	if err := os.WriteFile(cmdFile, []byte(cmdContent), 0o644); err != nil {
		t.Fatalf("failed to write global command file: %v", err)
	}

	commands, err := LoadCustomCommands(ws)
	if err != nil {
		t.Fatalf("LoadCustomCommands failed: %v", err)
	}

	if len(commands) != 1 {
		t.Fatalf("expected 1 command, got %d", len(commands))
	}

	cmd := commands[0]
	if cmd.Name != "review" {
		t.Errorf("expected name 'review', got %q", cmd.Name)
	}
	if cmd.Description != "Global review command" {
		t.Errorf("expected description 'Global review command', got %q", cmd.Description)
	}
	if len(cmd.Aliases) != 1 || cmd.Aliases[0] != "r" {
		t.Errorf("expected aliases [r], got %v", cmd.Aliases)
	}
}

func TestLoadCustomCommands_WorkspaceOverridesGlobalByName(t *testing.T) {
	tmpDir := t.TempDir()

	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	// Workspace command
	workspaceDir := filepath.Join(tmpDir, ".monke", "commands")
	if err := os.MkdirAll(workspaceDir, 0o755); err != nil {
		t.Fatalf("failed to create workspace commands directory: %v", err)
	}

	workspaceCmdFile := filepath.Join(workspaceDir, "commit.md")
	workspaceContent := `---
description: Workspace commit
aliases: [c, ci]
---
Workspace commit prompt.`
	if err := os.WriteFile(workspaceCmdFile, []byte(workspaceContent), 0o644); err != nil {
		t.Fatalf("failed to write workspace command file: %v", err)
	}

	// Global command with same name
	globalDir := filepath.Join(tmpDir, "global-commands")
	if err := os.MkdirAll(globalDir, 0o755); err != nil {
		t.Fatalf("failed to create global commands directory: %v", err)
	}

	userCommandsDirOverride = globalDir
	defer func() { userCommandsDirOverride = "" }()

	globalCmdFile := filepath.Join(globalDir, "commit.md")
	globalContent := `---
description: Global commit
aliases: [gc]
---
Global commit prompt.`
	if err := os.WriteFile(globalCmdFile, []byte(globalContent), 0o644); err != nil {
		t.Fatalf("failed to write global command file: %v", err)
	}

	commands, err := LoadCustomCommands(ws)
	if err != nil {
		t.Fatalf("LoadCustomCommands failed: %v", err)
	}

	if len(commands) != 1 {
		t.Fatalf("expected 1 command (workspace should override global by name), got %d", len(commands))
	}

	cmd := commands[0]
	if cmd.Name != "commit" {
		t.Errorf("expected name 'commit', got %q", cmd.Name)
	}
	if cmd.Description != "Workspace commit" {
		t.Errorf("expected description 'Workspace commit', got %q", cmd.Description)
	}
	if len(cmd.Aliases) != 2 || cmd.Aliases[0] != "c" || cmd.Aliases[1] != "ci" {
		t.Errorf("expected workspace aliases [c, ci], got %v", cmd.Aliases)
	}
}

func TestLoadCustomCommands_GlobalAliasConflictSkipsAliasOnly(t *testing.T) {
	tmpDir := t.TempDir()

	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	// Workspace command with aliases [c, ci]
	workspaceDir := filepath.Join(tmpDir, ".monke", "commands")
	if err := os.MkdirAll(workspaceDir, 0o755); err != nil {
		t.Fatalf("failed to create workspace commands directory: %v", err)
	}

	workspaceCmdFile := filepath.Join(workspaceDir, "commit.md")
	workspaceContent := `---
description: Workspace commit
aliases: [c, ci]
---
Workspace commit prompt.`
	if err := os.WriteFile(workspaceCmdFile, []byte(workspaceContent), 0o644); err != nil {
		t.Fatalf("failed to write workspace command file: %v", err)
	}

	// Global command with partially conflicting aliases [c, r]
	globalDir := filepath.Join(tmpDir, "global-commands")
	if err := os.MkdirAll(globalDir, 0o755); err != nil {
		t.Fatalf("failed to create global commands directory: %v", err)
	}

	userCommandsDirOverride = globalDir
	defer func() { userCommandsDirOverride = "" }()

	globalCmdFile := filepath.Join(globalDir, "review.md")
	globalContent := `---
description: Global review
aliases: [c, r]
---
Global review prompt.`
	if err := os.WriteFile(globalCmdFile, []byte(globalContent), 0o644); err != nil {
		t.Fatalf("failed to write global command file: %v", err)
	}

	commands, err := LoadCustomCommands(ws)
	if err != nil {
		t.Fatalf("LoadCustomCommands failed: %v", err)
	}

	if len(commands) != 2 {
		t.Fatalf("expected 2 commands (workspace + global), got %d", len(commands))
	}

	var workspaceCmd, globalCmd *CustomCommand
	for i := range commands {
		cmd := &commands[i]
		switch cmd.Name {
		case "commit":
			workspaceCmd = cmd
		case "review":
			globalCmd = cmd
		}
	}

	if workspaceCmd == nil || globalCmd == nil {
		t.Fatalf("expected both 'commit' and 'review' commands, got %v", commands)
	}

	if len(workspaceCmd.Aliases) != 2 || workspaceCmd.Aliases[0] != "c" || workspaceCmd.Aliases[1] != "ci" {
		t.Errorf("expected workspace aliases [c, ci], got %v", workspaceCmd.Aliases)
	}

	if len(globalCmd.Aliases) != 1 || globalCmd.Aliases[0] != "r" {
		t.Errorf("expected global aliases [r] after conflict filtering, got %v", globalCmd.Aliases)
	}
}

func TestLoadCustomCommands_NoGlobalDirNoError(t *testing.T) {
	tmpDir := t.TempDir()

	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	// Override global commands dir to a non-existent path
	userCommandsDirOverride = filepath.Join(tmpDir, "does-not-exist")
	defer func() { userCommandsDirOverride = "" }()

	commands, err := LoadCustomCommands(ws)
	if err != nil {
		t.Fatalf("LoadCustomCommands should not error when global directory doesn't exist: %v", err)
	}

	if len(commands) != 0 {
		t.Errorf("expected 0 commands when both workspace and global directories don't exist, got %d", len(commands))
	}
}

func TestLoadCustomCommandsNoDirectory(t *testing.T) {
	tmpDir := t.TempDir()

	// Ensure global commands do not affect this workspace-only test
	userCommandsDirOverride = filepath.Join(tmpDir, "no-global-commands")
	defer func() { userCommandsDirOverride = "" }()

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

	// Ensure global commands do not affect this workspace-only test
	userCommandsDirOverride = filepath.Join(tmpDir, "no-global-commands")
	defer func() { userCommandsDirOverride = "" }()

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
