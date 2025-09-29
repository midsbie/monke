package ioline

import (
	"golang.org/x/sys/unix"
)

// GetTerminalSize returns (cols, rows) for the TTY referenced by fd.
// Returns zeros if it cannot be determined.
func GetTerminalSize(fd int) (int, int) {
	ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
	if err != nil || ws == nil {
		return 0, 0
	}
	return int(ws.Col), int(ws.Row)
}
