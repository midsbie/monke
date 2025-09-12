package prompts

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog/log"
)

//go:embed defaults/*.md
var defaultPrompts embed.FS

type Loader struct {
	promptsDir string
	cache      map[string]string
}

type PromptInfo struct {
	Name        string
	Path        string
	IsEmbedded  bool
	Description string
}

// NewLoader creates a new prompt loader
// promptsDir is the directory to search for custom prompts (optional)
func NewLoader(promptsDir string) *Loader {
	return &Loader{
		promptsDir: promptsDir,
		cache:      make(map[string]string),
	}
}

// Get retrieves a prompt by name
// First checks custom prompts directory, then falls back to embedded defaults
func (l *Loader) Get(name string) (string, error) {
	// Check cache first
	if content, exists := l.cache[name]; exists {
		return content, nil
	}

	var content string
	var err error

	// Try custom prompts directory first
	if l.promptsDir != "" {
		customPath := filepath.Join(l.promptsDir, name+".md")
		if content, err = l.loadFromFile(customPath); err == nil {
			l.cache[name] = content
			return content, nil
		}
	}

	// Fall back to embedded defaults
	if content, err = l.loadFromEmbedded(name); err == nil {
		l.cache[name] = content
		return content, nil
	}

	return "", fmt.Errorf("prompt '%s' not found", name)
}

// MustGet retrieves a prompt by name, panics if not found
func (l *Loader) MustGet(name string) string {
	content, err := l.Get(name)
	if err != nil {
		panic(fmt.Sprintf("failed to load prompt '%s': %v", name, err))
	}
	return content
}

// List returns all available prompts
func (l *Loader) List() ([]PromptInfo, error) {
	var prompts []PromptInfo
	seen := make(map[string]bool)

	// Add custom prompts first
	if l.promptsDir != "" {
		if customPrompts, err := l.listCustomPrompts(); err == nil {
			for _, prompt := range customPrompts {
				prompts = append(prompts, prompt)
				seen[prompt.Name] = true
			}
		} else {
			log.Debug().Err(err).Str("dir", l.promptsDir).Msg("failed to list custom prompts")
		}
	}

	// Add embedded prompts (skip duplicates)
	if embeddedPrompts, err := l.listEmbeddedPrompts(); err == nil {
		for _, prompt := range embeddedPrompts {
			if !seen[prompt.Name] {
				prompts = append(prompts, prompt)
			}
		}
	} else {
		log.Warn().Err(err).Msg("failed to list embedded prompts")
	}

	return prompts, nil
}

// Reload clears the cache and forces fresh loading
func (l *Loader) Reload() {
	l.cache = make(map[string]string)
}

func (l *Loader) loadFromFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(content)), nil
}

func (l *Loader) loadFromEmbedded(name string) (string, error) {
	path := fmt.Sprintf("defaults/%s.md", name)
	content, err := defaultPrompts.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(content)), nil
}

func (l *Loader) listCustomPrompts() ([]PromptInfo, error) {
	var prompts []PromptInfo

	entries, err := os.ReadDir(l.promptsDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}

		name := strings.TrimSuffix(entry.Name(), ".md")
		path := filepath.Join(l.promptsDir, entry.Name())

		prompt := PromptInfo{
			Name:       name,
			Path:       path,
			IsEmbedded: false,
		}

		// Try to extract description from first line if it's a comment
		if desc := l.extractDescription(path); desc != "" {
			prompt.Description = desc
		}

		prompts = append(prompts, prompt)
	}

	return prompts, nil
}

func (l *Loader) listEmbeddedPrompts() ([]PromptInfo, error) {
	var prompts []PromptInfo

	err := fs.WalkDir(defaultPrompts, "defaults", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}

		name := strings.TrimSuffix(d.Name(), ".md")

		prompt := PromptInfo{
			Name:       name,
			Path:       path,
			IsEmbedded: true,
		}

		// Try to extract description from embedded file
		if desc := l.extractEmbeddedDescription(path); desc != "" {
			prompt.Description = desc
		}

		prompts = append(prompts, prompt)
		return nil
	})

	return prompts, err
}

func (l *Loader) extractDescription(path string) string {
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return l.parseDescription(string(content))
}

func (l *Loader) extractEmbeddedDescription(path string) string {
	content, err := defaultPrompts.ReadFile(path)
	if err != nil {
		return ""
	}
	return l.parseDescription(string(content))
}

func (l *Loader) parseDescription(content string) string {
	lines := strings.Split(content, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)

		// Look for comment-style description
		if strings.HasPrefix(line, "<!-- ") && strings.HasSuffix(line, " -->") {
			return strings.TrimSpace(line[5 : len(line)-4])
		}

		// Skip empty lines
		if line == "" {
			continue
		}

		// Stop at first non-empty, non-comment line
		break
	}
	return ""
}
