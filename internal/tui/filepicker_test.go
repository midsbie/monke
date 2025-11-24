package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFilter_SubstringQuery(t *testing.T) {
	items := []string{
		"cmd/monke/tui.go",
		"internal/tui/",
		"internal/tui/input.go",
		"internal/tui/filepicker.go",
		"internal/app/tutorial.go",
	}

	tests := []struct {
		name     string
		query    string
		expected []string
	}{
		{
			name:  "basename match ranks higher than path match",
			query: "tui",
			expected: []string{
				"cmd/monke/tui.go",
				"internal/tui/",
				"internal/tui/filepicker.go",
				"internal/tui/input.go",
			},
		},
		{
			name:  "empty query returns first maxc items",
			query: "",
			expected: []string{
				"cmd/monke/tui.go",
				"internal/tui/",
				"internal/tui/input.go",
				"internal/tui/filepicker.go",
				"internal/app/tutorial.go",
			},
		},
		{
			name:     "no matches returns empty",
			query:    "nonexistent",
			expected: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := filter(tt.query, items, 10)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFilter_SubstringQueryWithTrailingSlash(t *testing.T) {
	items := []string{
		"cmd/monke/tui.go",
		"internal/tui/",
		"internal/tui/input.go",
	}

	tests := []struct {
		name     string
		query    string
		expected []string
	}{
		{
			name:  "trailing slash prioritizes directories",
			query: "tui/",
			expected: []string{
				"internal/tui/",         // basename + directory bonus: score 21
				"cmd/monke/tui.go",      // basename match only: score 11
				"internal/tui/input.go", // path match only: score 1
			},
		},
		{
			name:  "without trailing slash, dirs and files rank equally",
			query: "tui",
			expected: []string{
				"cmd/monke/tui.go",      // basename match: score 11
				"internal/tui/",         // basename match: score 11
				"internal/tui/input.go", // path match: score 1
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := filter(tt.query, items, 10)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFilter_SlashQuery(t *testing.T) {
	items := []string{
		"internal/tui/",
		"internal/tui/input.go",
		"internal/tui/filepicker.go",
		"internal/app/tui.go",
		"cmd/monke/tui.go",
	}

	tests := []struct {
		name    string
		query   string
		wantTop string // the expected top result
	}{
		{
			name:    "slash query with basename match",
			query:   "int/tui",
			wantTop: "internal/tui/", // should rank high due to basename match
		},
		{
			name:    "slash query prioritizes exact path segment",
			query:   "internal/tui",
			wantTop: "internal/tui/", // exact segment match
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := filter(tt.query, items, 10)
			assert.NotEmpty(t, result, "expected at least one result")
			assert.Equal(t, tt.wantTop, result[0], "expected %s to rank first", tt.wantTop)
		})
	}
}

func TestFilter_SlashQueryWithTrailingSlash(t *testing.T) {
	items := []string{
		"internal/tui/",
		"internal/tui/input.go",
		"internal/app/tui.go",
	}

	tests := []struct {
		name     string
		query    string
		expected []string
	}{
		{
			name:  "trailing slash in slash query prioritizes directories",
			query: "tui/",
			expected: []string{
				"internal/tui/",         // basename + directory bonus
				"internal/app/tui.go",   // basename match only
				"internal/tui/input.go", // path match only
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := filter(tt.query, items, 10)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFilter_MaxItemsLimit(t *testing.T) {
	items := []string{
		"file1.go",
		"file2.go",
		"file3.go",
		"file4.go",
		"file5.go",
	}

	result := filter("file", items, 3)
	assert.Len(t, result, 3, "should respect maxc limit")
}

func TestFilter_CaseInsensitive(t *testing.T) {
	items := []string{
		"internal/TUI/",
		"cmd/monke/TUI.go",
	}

	result := filter("tui", items, 10)
	assert.Len(t, result, 2, "should match case-insensitively")
}
