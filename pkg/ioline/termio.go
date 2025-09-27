package ioline

import (
	"fmt"
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

// EnableRawMode sets raw mode on fd and returns a restore func.
// Caller must defer the returned restore.
func EnableRawMode(fd int) (func() error, error) {
	// Get current state
	oldState, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, fmt.Errorf("get termios: %w", err)
	}

	// Create a copy and modify for raw mode
	raw := *oldState

	// Input flags - disable break processing, CR->NL, parity checks, strip, XON/XOFF
	raw.Iflag &^= unix.BRKINT | unix.ICRNL | unix.INPCK | unix.ISTRIP | unix.IXON
	// Output flags - disable post processing
	raw.Oflag &^= unix.OPOST
	// Control flags - set 8 bit chars
	raw.Cflag |= unix.CS8
	// Local flags - disable echo, canonical, extended processing and signals
	raw.Lflag &^= unix.ECHO | unix.ICANON | unix.IEXTEN | unix.ISIG
	// Control chars - return each byte, no timeout
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0

	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &raw); err != nil {
		return nil, fmt.Errorf("set termios: %w", err)
	}

	var once sync.Once
	return func() error {
		var e error
		once.Do(func() { e = unix.IoctlSetTermios(fd, unix.TCSETS, oldState) })
		return e
	}, nil
}

// IsStdinTerminal reports whether stdin is a terminal.
func IsStdinTerminal() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// GetTerminalSize returns (cols, rows) for the TTY referenced by fd.
// Returns zeros if it cannot be determined.
func GetTerminalSize(fd int) (int, int) {
	ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
	if err != nil || ws == nil {
		return 0, 0
	}
	return int(ws.Col), int(ws.Row)
}
