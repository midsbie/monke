package matcher

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTokenizeSlashQuery(t *testing.T) {
	t.Run("basic tokens", func(t *testing.T) {
		got := TokenizeSlashQuery("i/s/sn")
		require.Equal(t, []string{"i", "s", "sn"}, got)
	})

	t.Run("trims empties and lowercases", func(t *testing.T) {
		got := TokenizeSlashQuery("  I/ / Sn /  ")
		require.Equal(t, []string{"i", "sn"}, got)
	})

	t.Run("all empties -> empty result", func(t *testing.T) {
		got := TokenizeSlashQuery("/// ")
		require.Empty(t, got)
	})
}

func TestSegmentPrefixMatcher_PositiveMatches(t *testing.T) {
	m := SegmentPrefixMatcher{}
	path := "internal/strcase/snake.go"

	// i/s/sn -> internal/strcase/snake.go
	score, ok := m.Match(path, []string{"i", "s", "sn"})
	require.True(t, ok)
	require.Greater(t, score, 0)

	// full basename prefix match for last token
	score2, ok := m.Match(path, []string{"internal", "strcase", "snake"})
	require.True(t, ok)
	require.Greater(t, score2, 0)

	// last token including extension matches
	score3, ok := m.Match(path, []string{"internal", "strcase", "snake.go"})
	require.True(t, ok)
	require.Greater(t, score3, score2)

	// forward match from 2nd segment
	score4, ok := m.Match(path, []string{"str", "sn"})
	require.True(t, ok)
	require.Less(t, score4, score3)

	// can skip segments, but scores lower than consecutive
	pathWithSkip := "internal/foo/strcase/snake.go"
	scoreSkip, ok := m.Match(pathWithSkip, []string{"i", "s", "sn"})
	require.True(t, ok)
	require.Less(t, scoreSkip, score)
}

func TestSegmentPrefixMatcher_NegativeMatches(t *testing.T) {
	m := SegmentPrefixMatcher{}
	path := "internal/strcase/snake.go"

	// No matching segment
	_, ok := m.Match(path, []string{"x"})
	require.False(t, ok)

	// Intermediate token not found
	_, ok = m.Match(path, []string{"internal", "x", "sn"})
	require.False(t, ok)

	// Wrong order (first lands on last segment, next cannot advance)
	_, ok = m.Match(path, []string{"sn", "s"})
	require.False(t, ok)

	// Only empty tokens -> no match
	_, ok = m.Match(path, []string{"", "  "})
	require.False(t, ok)
}
