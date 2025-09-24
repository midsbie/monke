package tools

import "strings"

func escapePath(s string) string {
	// wrap in single quotes and escape embedded single quotes POSIX-style: ' -> '\''
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func truncateForPreview(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
