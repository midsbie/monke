package tui

import "strings"

func RenderVertical(blocks ...string) string {
	return strings.Join(blocks, "\n")
}

func RenderHorizontal(blocks ...string) string {
	return strings.Join(blocks, "")
}

type StringBuilder struct {
	b strings.Builder
}

func (sb *StringBuilder) Write(s string) {
	if s != "" {
		sb.b.WriteString(s)
	}
}

func (sb *StringBuilder) WriteLine(s string) {
	if s != "" {
		sb.b.WriteString(s)
		sb.b.WriteString("\n")
	}
}

func (sb *StringBuilder) String() string {
	return sb.b.String()
}

func CountLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}
