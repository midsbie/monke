package commands

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/midsbie/monke/internal/workspace"
	"gopkg.in/yaml.v3"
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

// LoadCustomCommands loads all custom commands from .monke/commands/ in the workspace.
// Returns empty slice if directory doesn't exist or on error.
func LoadCustomCommands(ws *workspace.Workspace) ([]CustomCommand, error) {
	if ws == nil {
		return nil, nil
	}

	// Look for .monke/commands/ directory in workspace root
	commandsPath, err := ws.JoinRel(".monke", "commands")
	if err != nil {
		return nil, nil // Invalid path, skip
	}

	entries, err := os.ReadDir(commandsPath.Abs())
	if err != nil {
		return nil, nil // Directory doesn't exist, skip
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

		filePath, err := commandsPath.Join(entry.Name())
		if err != nil {
			continue
		}

		cmd, err := parseCommandFile(name, filePath.Abs())
		if err != nil {
			continue // Skip malformed files
		}

		commands = append(commands, cmd)
	}

	return commands, nil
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
