package ioline

import (
	"unicode/utf8"

	runewidth "github.com/mattn/go-runewidth"
)

// visualWidthStr returns on-screen width of s, ignoring ANSI escape sequences.
func visualWidthStr(s string) int {
	w := 0
	inEsc := false
	escCSI := false
	for i := 0; i < len(s); {
		b := s[i]
		if inEsc {
			// Very simple ANSI escape skipper: ESC [ ... letter
			if !escCSI {
				if b == '[' {
					escCSI = true
					i++
					continue
				}
				// non-CSI: skip one and stop escape
				inEsc, escCSI = false, false
				i++
				continue
			}
			if (b >= '@' && b <= 'Z') || (b >= 'a' && b <= 'z') {
				inEsc, escCSI = false, false
			}
			i++
			continue
		}
		if b == 0x1b { // ESC
			inEsc, escCSI = true, false
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if sz == 0 {
			break
		}
		w += runewidth.RuneWidth(r)
		i += sz
	}
	return w
}

func visualWidthRunes(r []rune) int {
	w := 0
	for _, ch := range r {
		w += runewidth.RuneWidth(ch)
	}
	return w
}
