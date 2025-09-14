package prompts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseDescription(t *testing.T) {
	// parseDescription is an unexported method, but we can test it
	// via a nil loader instance as it doesn't depend on loader state.
	var l *Loader

	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "valid description on first line",
			content: "<!-- This is a description -->\n# Some Title",
			want:    "This is a description",
		},
		{
			name:    "description with extra whitespace",
			content: "<!--   Trimmed description   -->\nContent",
			want:    "Trimmed description",
		},
		{
			name:    "description after empty lines",
			content: "\n\n<!-- Another description -->\nContent",
			want:    "Another description",
		},
		{
			name:    "no description present",
			content: "# A prompt without a description",
			want:    "",
		},
		{
			name:    "stops at first non-empty non-comment line",
			content: "Some text\n<!-- This should be ignored -->",
			want:    "",
		},
		{
			name:    "empty content",
			content: "",
			want:    "",
		},
		{
			name:    "only whitespace content",
			content: "   \n\t\n ",
			want:    "",
		},
		{
			name:    "malformed comment",
			content: "<!-- Not a valid closing tag",
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := l.parseDescription(tt.content); got != tt.want {
				t.Errorf("parseDescription() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoader_Get_and_MustGet(t *testing.T) {
	// Create a temporary directory for custom prompts
	promptsDir := t.TempDir()
	customPromptPath := filepath.Join(promptsDir, "custom.md")
	err := os.WriteFile(customPromptPath, []byte("Custom prompt content"), 0644)
	require.NoError(t, err)

	// Create a loader pointing to the temporary directory
	loader := NewLoader(promptsDir)

	t.Run("get custom prompt", func(t *testing.T) {
		content, err := loader.Get("custom")
		require.NoError(t, err)
		assert.Equal(t, "Custom prompt content", content)
	})

	t.Run("get embedded prompt", func(t *testing.T) {
		// "agent" is a known embedded prompt
		content, err := loader.Get("agent")
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(content, "<!-- Default system prompt for the Monke code agent -->"))
	})

	t.Run("get non-existent prompt", func(t *testing.T) {
		_, err := loader.Get("nonexistent")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "prompt 'nonexistent' not found")
	})

	t.Run("must get success", func(t *testing.T) {
		assert.NotPanics(t, func() {
			content := loader.MustGet("custom")
			assert.Equal(t, "Custom prompt content", content)
		})
	})

	t.Run("must get panic", func(t *testing.T) {
		assert.Panics(t, func() {
			loader.MustGet("nonexistent")
		})
	})

	t.Run("get with no custom dir", func(t *testing.T) {
		noCustomLoader := NewLoader("")
		content, err := noCustomLoader.Get("agent")
		require.NoError(t, err)
		assert.NotEmpty(t, content)

		_, err = noCustomLoader.Get("custom") // This was in the temp dir
		require.Error(t, err)
	})
}

func TestLoader_Caching_and_Reload(t *testing.T) {
	promptsDir := t.TempDir()
	promptPath := filepath.Join(promptsDir, "test.md")
	err := os.WriteFile(promptPath, []byte("Initial content"), 0644)
	require.NoError(t, err)

	loader := NewLoader(promptsDir)

	// 1. Get the prompt, which should cache it
	content1, err := loader.Get("test")
	require.NoError(t, err)
	assert.Equal(t, "Initial content", content1)

	// 2. Change the file on disk
	err = os.WriteFile(promptPath, []byte("Updated content"), 0644)
	require.NoError(t, err)

	// 3. Get the prompt again, should return the cached version
	content2, err := loader.Get("test")
	require.NoError(t, err)
	assert.Equal(t, "Initial content", content2)

	// 4. Reload the loader to clear the cache
	loader.Reload()

	// 5. Get the prompt again, should return the updated content
	content3, err := loader.Get("test")
	require.NoError(t, err)
	assert.Equal(t, "Updated content", content3)
}

func TestLoader_List(t *testing.T) {
	// Setup custom prompts
	promptsDir := t.TempDir()
	err := os.WriteFile(filepath.Join(promptsDir, "custom1.md"), []byte("<!-- Custom 1 Desc -->\nContent"), 0644)
	require.NoError(t, err)
	err = os.WriteFile(filepath.Join(promptsDir, "custom2.md"), []byte("Content without desc"), 0644)
	require.NoError(t, err)
	// This one will be overridden by the custom one
	err = os.WriteFile(filepath.Join(promptsDir, "agent.md"), []byte("<!-- Custom Agent -->\nContent"), 0644)
	require.NoError(t, err)

	loader := NewLoader(promptsDir)
	prompts, err := loader.List()
	require.NoError(t, err)

	// Create a map for easy lookup
	promptMap := make(map[string]PromptInfo)
	for _, p := range prompts {
		promptMap[p.Name] = p
	}

	// Check custom prompts
	assert.Contains(t, promptMap, "custom1")
	assert.Equal(t, "Custom 1 Desc", promptMap["custom1"].Description)
	assert.False(t, promptMap["custom1"].IsEmbedded)

	assert.Contains(t, promptMap, "custom2")
	assert.Empty(t, promptMap["custom2"].Description)
	assert.False(t, promptMap["custom2"].IsEmbedded)

	// Check that custom 'agent' overrides embedded 'agent'
	assert.Contains(t, promptMap, "agent")
	assert.Equal(t, "Custom Agent", promptMap["agent"].Description)
	assert.False(t, promptMap["agent"].IsEmbedded)

	// Check that other embedded prompts are still listed
	// We know 'agent' is an embedded prompt, so there should be at least one.
	// The test setup overrides it, so we check that the total number of prompts
	// is correct (2 custom + number of embedded).
	// Let's list embedded directly to get the count.
	embedded, err := loader.listEmbeddedPrompts()
	require.NoError(t, err)

	// Total should be 2 custom + (all embedded - 1 overridden)
	// The custom 'agent' replaces the embedded one in the list.
	assert.Len(t, prompts, 2+len(embedded))
}
