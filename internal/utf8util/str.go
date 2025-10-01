package utf8util

import "unicode/utf8"

func TrimToValidUTF8(b []byte) []byte {
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return b
}

// Ellipsis returns a preview of s limited to n runes, appending an ellipsis if truncated.
// Keeps logs informative without spamming full content.
func Ellipsis(s string, n int) string {
	if n <= 0 || s == "" {
		return s
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	// Walk runes to avoid splitting multi-byte characters.
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos] + "…"
		}
		i++
	}
	return s
}
