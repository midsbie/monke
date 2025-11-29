package commands

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/workspace"
)

// CustomCommand represents a user-defined command loaded from .monke/commands/
type CustomCommand struct {
	Name        string
	Description string
	Aliases     []string
	Prompt      string
}

// frontMatter represents the YAML front matter in a command file.
type frontMatter struct {
	Description string   `yaml:"description"`
	Aliases     []string `yaml:"aliases"`
}

// userCommandsDirOverride is used in tests to override the global commands directory.
var userCommandsDirOverride string

// LoadCustomCommands loads all custom commands from the workspace (.monke/commands/)
// and from the user config directory (~/.config/monke/commands).
// Workspace commands take precedence over global ones. Conflicts are resolved
// at the command name and alias level with warnings logged for any skips.
func LoadCustomCommands(ws *workspace.Workspace) ([]CustomCommand, error) {
	if ws == nil {
		return nil, nil
	}

	seenNames := make(map[string]string)
	seenAliases := make(map[string]string)

	workspaceCommands := loadWorkspaceCommands(ws, seenNames, seenAliases)
	globalCommands := loadGlobalCommands(seenNames, seenAliases)

	all := append(workspaceCommands, globalCommands...)
	return all, nil
}

// loadWorkspaceCommands loads commands from the workspace .monke/commands directory
// and records their names and aliases as coming from the workspace.
func loadWorkspaceCommands(ws *workspace.Workspace, seenNames, seenAliases map[string]string) []CustomCommand {
	commandsPath, err := ws.JoinRel(".monke", "commands")
	if err != nil {
		return nil // Invalid path, skip
	}

	cmds := loadCustomCommandsFromDir(commandsPath.Abs())
	for _, cmd := range cmds {
		seenNames[cmd.Name] = "workspace:" + cmd.Name
		for _, alias := range cmd.Aliases {
			seenAliases[alias] = "workspace:" + cmd.Name
		}
	}
	return cmds
}

// loadGlobalCommands loads commands from the global user config directory and
// applies granular conflict resolution against the provided seenNames/seenAliases maps.
func loadGlobalCommands(seenNames, seenAliases map[string]string) []CustomCommand {
	dir, err := userCommandsDir()
	if err != nil {
		slog.Warn("Failed to determine user commands directory; skipping global custom commands", "error", err)
		return nil
	}

	raw := loadCustomCommandsFromDir(dir)
	if len(raw) == 0 {
		return nil
	}

	var result []CustomCommand
	for _, cmd := range raw {
		// Name conflict: skip entire global command
		if source, exists := seenNames[cmd.Name]; exists {
			slog.Warn("Skipping global custom command due to name conflict",
				"command", cmd.Name,
				"conflicts_with", source)
			continue
		}

		// Alias conflicts: skip only conflicting aliases
		validAliases := make([]string, 0, len(cmd.Aliases))
		for _, alias := range cmd.Aliases {
			if source, exists := seenAliases[alias]; exists {
				slog.Warn("Skipping alias for global custom command due to conflict",
					"command", cmd.Name,
					"alias", alias,
					"conflicts_with", source)
				continue
			}
			validAliases = append(validAliases, alias)
			seenAliases[alias] = "global:" + cmd.Name
		}

		cmd.Aliases = validAliases
		result = append(result, cmd)
		seenNames[cmd.Name] = "global:" + cmd.Name
	}

	return result
}

// loadCustomCommandsFromDir scans a directory for markdown command files and
// returns parsed CustomCommand entries. It returns an empty slice if the
// directory does not exist or cannot be read.
func loadCustomCommandsFromDir(dir string) []CustomCommand {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil // Directory doesn't exist or is unreadable; skip
	}

	var commands []CustomCommand
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		// Only process .md files
		if !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}

		// Command name is filename without .md extension
		name := strings.TrimSuffix(entry.Name(), ".md")
		filePath := filepath.Join(dir, entry.Name())

		cmd, err := parseCommandFile(name, filePath)
		if err != nil {
			continue // Skip malformed files
		}

		commands = append(commands, cmd)
	}

	return commands
}

// userCommandsDir returns the platform-specific user commands directory path.
// By default, this is $XDG_CONFIG_HOME/monke/commands or the OS equivalent.
func userCommandsDir() (string, error) {
	if userCommandsDirOverride != "" {
		return userCommandsDirOverride, nil
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("get user config dir: %w", err)
	}
	return filepath.Join(configDir, config.ConfigDirName, "commands"), nil
}

// parseCommandFile parses a single command markdown file with YAML front matter.
func parseCommandFile(name, path string) (CustomCommand, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return CustomCommand{}, err
	}

	// Parse front matter and prompt content
	fm, prompt, err := splitFrontMatter(data)
	if err != nil {
		return CustomCommand{}, err
	}

	return CustomCommand{
		Name:        name,
		Description: fm.Description,
		Aliases:     fm.Aliases,
		Prompt:      prompt,
	}, nil
}

// splitFrontMatter separates YAML front matter from markdown content.
// Expects format:
// ---
// key: value
// ---
// Content here
func splitFrontMatter(data []byte) (frontMatter, string, error) {
	const delimiter = "---"

	lines := bytes.Split(data, []byte("\n"))
	if len(lines) < 3 {
		return frontMatter{}, string(data), nil // No front matter
	}

	// Check if file starts with front matter delimiter
	if string(bytes.TrimSpace(lines[0])) != delimiter {
		return frontMatter{}, string(data), nil // No front matter
	}

	// Find closing delimiter
	var endIdx int
	var found bool
	for i := 1; i < len(lines); i++ {
		if string(bytes.TrimSpace(lines[i])) == delimiter {
			endIdx = i
			found = true
			break
		}
	}

	if !found {
		return frontMatter{}, "", fmt.Errorf("unclosed front matter")
	}

	// Parse YAML front matter
	var fm frontMatter
	yamlData := bytes.Join(lines[1:endIdx], []byte("\n"))
	if err := yaml.Unmarshal(yamlData, &fm); err != nil {
		return frontMatter{}, "", fmt.Errorf("invalid YAML front matter: %w", err)
	}

	// Rest is the prompt content
	promptLines := lines[endIdx+1:]
	prompt := string(bytes.TrimSpace(bytes.Join(promptLines, []byte("\n"))))

	return fm, prompt, nil
}
