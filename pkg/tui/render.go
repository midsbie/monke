package tui

import "strings"

func RenderVertical(blocks ...string) string {
	return strings.Join(blocks, "\n")
}

func RenderHorizontal(blocks ...string) string {
	return strings.Join(blocks, "")
}
