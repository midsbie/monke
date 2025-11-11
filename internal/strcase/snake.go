package strcase

import (
	"strings"
	"unicode"
)

// LowerSnake converts s to lowercase snake_case: "RUN_COMMAND" => "run_command",
// "RunCommand" => "run_command", "run-command" -> "run_command".
func LowerSnake(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	rs := []rune(s)
	var b strings.Builder
	b.Grow(len(rs) + 4)
	lastUnderscore := false
	writeUnderscore := func() {
		if b.Len() > 0 && !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}

	for i, r := range rs {
		switch r {
		case ' ', '_', '-', '.', '/', '\\', ':':
			writeUnderscore()
			continue
		}

		if unicode.IsUpper(r) {
			if i > 0 {
				prev := rs[i-1]
				nextLower := i+1 < len(rs) && unicode.IsLower(rs[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
					writeUnderscore()
				}
			}

			r = unicode.ToLower(r)
		}

		b.WriteRune(r)
		lastUnderscore = false
	}

	out := b.String()
	out = strings.Trim(out, "_")

	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}

	return out
}
