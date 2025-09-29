package ioline

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"unicode"

	"golang.org/x/term"
)

const (
	// ANSI escape sequences for terminal control
	carriageReturn   = "\r"
	carriageReturnLF = "\r\n"
	cursorUpFmt      = "\x1b[%dA"
	clearLine        = "\x1b[2K"
	cursorDownAndCR  = "\x1b[1B\r"
	cursorLeftFmt    = "\x1b[%dD"
	cursorRightFmt   = "\x1b[%dC"
	// ESC[2J clear screen, ESC[H cursor home; then redraw
	clearScreenAndHome = "\x1b[2J\x1b[H"
)

// Editor implements a simple readline-like line editor.
// It uses raw terminal mode and ANSI sequences; Linux/Unix only.
type Editor struct {
	in     io.Reader
	out    io.Writer
	prompt string

	buf    []rune
	cursor int // index in runes

	cols          int
	lastRows      int
	lastCursorRow int
}

func NewEditor(in io.Reader, out io.Writer) *Editor {
	return &Editor{in: in, out: out}
}

// ReadLine reads a line with the configured keybindings and returns it without the trailing
// newline.  If the buffer is empty and the user hits Ctrl-D, it returns io.EOF.
func (e *Editor) ReadLine(ctx context.Context, prompt string) (string, error) {
	e.prompt = prompt
	e.buf = e.buf[:0]
	e.cursor, e.lastRows, e.lastCursorRow = 0, 0, 0

	f, ok := e.in.(*os.File)
	if !ok {
		return "", ErrInvalidReader
	}

	fd := int(f.Fd())
	if term.IsTerminal(fd) {
		olds, err := term.MakeRaw(fd)
		if err != nil {
			return "", err
		}

		defer func() { _ = term.Restore(fd, olds) }()
	}

	reader, err := NewReader(f)
	if err != nil {
		return "", err
	}

	// Per-call reader, channels, and shutdown.
	keyCh := make(chan Key, 64)
	errCh := make(chan error, 1)

	// Derive a cancellable context to stop the goroutine and ReadKey.
	ctx, cancel := context.WithCancel(ctx)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			k, err := reader.ReadKey(ctx) // MUST return on ctx.Done
			if err != nil {
				// propagate terminal EOF or cancellation
				select {
				case errCh <- err:
				default:
				}
				return
			}
			keyCh <- k
		}
	}()

	defer func() {
		cancel()           // request stop
		<-done             // join
		_ = reader.Close() // close fds
	}()

	// Initial render
	if err := e.render(); err != nil {
		return "", err
	}

	// Listen for terminal resize
	winch := make(chan os.Signal, 4)
	signal.Notify(winch, syscall.SIGWINCH)
	defer func() {
		// A signal may still be delivered to winch after Stop returns; closing a channel
		// used by signal.Notify can panic with “send on closed channel”.
		signal.Stop(winch)
		close(winch)
	}()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()

		case <-winch:
			if err := e.render(); err != nil {
				return "", err
			}

		case err := <-errCh:
			return "", err

		case k := <-keyCh:
			switch {
			case k.Alt:
				switch k.Kind {
				case KeyBackspace:
					e.deleteWordBackward()
				case KeyLeft:
					e.moveWordBackward()
				case KeyRight:
					e.moveWordForward()
				case KeyRune:
					switch k.Rune {
					case 'b', 'B':
						e.moveWordBackward()
					case 'f', 'F':
						e.moveWordForward()
					case 'd', 'D':
						e.deleteWordForward()
					}
				}

			case k.Ctrl:
				switch k.Kind {
				case KeyLeft:
					e.moveWordBackward()
				case KeyRight:
					e.moveWordForward()
				}

			default:
				switch k.Kind {
				case KeyEnter:
					s, err := e.submit()
					return s, err
				case KeyRune:
					e.insertRune(k.Rune)
				case KeyBackspace:
					e.backspace()
				case KeyDelete:
					e.deleteAtCursor()
				case KeyLeft:
					e.moveBackward()
				case KeyRight:
					e.moveForward()
				case KeyHome:
					e.moveHome()
				case KeyEnd:
					e.moveEnd()
				case KeyCtrlL:
					e.clearScreen()
				case KeyCtrlD:
					if len(e.buf) < 1 {
						return "", io.EOF
					}

					e.deleteAtCursor()
				case KeyCtrlK:
					e.killToEnd()
				case KeyCtrlU:
					e.killToHome()
				}
			}

			if err := e.render(); err != nil {
				return "", err
			}
		}
	}
}

func (e *Editor) submit() (string, error) {
	// Ensure the newline lands after the entire rendered block.
	e.cursor = len(e.buf)
	if err := e.render(); err != nil {
		return "", err
	}

	if _, err := fmt.Fprint(e.out, carriageReturnLF); err != nil {
		return "", err
	}
	return string(e.buf), nil
}

func (e *Editor) insertRune(r rune) {
	// Insert at cursor
	if e.cursor == len(e.buf) {
		e.buf = append(e.buf, r)
		e.cursor++
		return
	}
	e.buf = append(e.buf, 0)
	copy(e.buf[e.cursor+1:], e.buf[e.cursor:])
	e.buf[e.cursor] = r
	e.cursor++
}

func (e *Editor) backspace() {
	if e.cursor == 0 || len(e.buf) == 0 {
		return
	}
	copy(e.buf[e.cursor-1:], e.buf[e.cursor:])
	e.buf = e.buf[:len(e.buf)-1]
	e.cursor--
}

func (e *Editor) deleteAtCursor() {
	if e.cursor >= len(e.buf) || len(e.buf) == 0 {
		return
	}
	copy(e.buf[e.cursor:], e.buf[e.cursor+1:])
	e.buf = e.buf[:len(e.buf)-1]
}

func (e *Editor) killToEnd() {
	e.buf = e.buf[:e.cursor]
}

func (e *Editor) killToHome() {
	e.buf = append([]rune{}, e.buf[e.cursor:]...)
	e.cursor = 0
}

func (e *Editor) moveHome() {
	e.cursor = 0
}

func (e *Editor) moveEnd() {
	e.cursor = len(e.buf)
}

func (e *Editor) moveBackward() {
	if e.cursor > 0 {
		e.cursor--
	}
}

func (e *Editor) moveWordBackward() {
	if e.cursor == 0 {
		return
	}
	i := e.cursor

	// Skip any spaces first
	for i > 0 && isSpace(e.buf[i-1]) {
		i--
	}

	if i > 0 {
		pred := getSkipWordPred(e.buf[i-1])
		// Then move over word characters
		for i > 0 && pred(e.buf[i-1]) {
			i--
		}
	}
	e.cursor = i
}

func (e *Editor) moveForward() {
	if e.cursor < len(e.buf) {
		e.cursor++
	}
}

func (e *Editor) moveWordForward() {
	i := e.cursor
	n := len(e.buf)
	// Skip spaces
	for i < n && unicode.IsSpace(e.buf[i]) {
		i++
	}

	if i < n {
		pred := getSkipWordPred(e.buf[i])
		for i < n && pred(e.buf[i]) {
			i++
		}
	}

	e.cursor = i
}

func (e *Editor) deleteWordBackward() {
	start := e.cursor
	e.moveWordBackward()
	if e.cursor < start {
		copy(e.buf[e.cursor:], e.buf[start:])
		e.buf = e.buf[:len(e.buf)-(start-e.cursor)]
	}
}

func (e *Editor) deleteWordForward() {
	start := e.cursor
	e.moveWordForward()
	if e.cursor > start {
		copy(e.buf[start:], e.buf[e.cursor:])
		e.buf = e.buf[:len(e.buf)-(e.cursor-start)]
		e.cursor = start
	}
}

type skipWordPred = func(rune) bool

func getSkipWordPred(r rune) skipWordPred {
	if isWord(r) {
		return isWord
	}

	// punctuation / symbols / misc: consume as one run
	return func(r rune) bool { return !isSpace(r) && !isWord(r) }
}

func isSpace(r rune) bool { return unicode.IsSpace(r) }

func isWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// TODO: implement incremental rendering to reduce flicker
func (e *Editor) render() error {
	// Recompute size each render so resizes are applied promptly.
	e.ensureSize()

	// Ensure sane defaults
	if e.lastRows <= 0 {
		e.lastRows = 1
	}
	if e.lastCursorRow < 0 {
		e.lastCursorRow = 0
	}

	// Move to beginning of current row
	if _, err := fmt.Fprint(e.out, carriageReturn); err != nil {
		return err
	}

	// Move up to the top of the previously rendered block
	if e.lastCursorRow > 0 {
		if _, err := fmt.Fprintf(e.out, cursorUpFmt, e.lastCursorRow); err != nil {
			return err
		}
		if _, err := fmt.Fprint(e.out, carriageReturn); err != nil {
			return err
		}
	}

	// Clear the previous block from top to bottom without scrolling
	for i := 0; i < e.lastRows; i++ {
		if _, err := fmt.Fprint(e.out, clearLine); err != nil {
			return err
		}
		if i < e.lastRows-1 {
			if _, err := fmt.Fprint(e.out, cursorDownAndCR); err != nil {
				return err
			}
		}
	}
	// Return to the top of the block
	if e.lastRows > 1 {
		if _, err := fmt.Fprintf(e.out, cursorUpFmt, e.lastRows-1); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprint(e.out, carriageReturn); err != nil {
		return err
	}

	// Render prompt + buffer from top
	p := e.prompt
	s := string(e.buf)
	if _, err := fmt.Fprintf(e.out, "%s%s", p, s); err != nil {
		return err
	}

	// Compute target cursor location
	cols := e.cols
	if cols <= 0 {
		cols = 80
	}

	promptWidth := visualWidthStr(p)
	printedCells := promptWidth + visualWidthRunes(e.buf)
	cur := promptWidth + visualWidthRunes(e.buf[:e.cursor])
	endingRow, endingCol := printedCells/cols, printedCells%cols
	cursorRow, cursorCol := cur/cols, cur%cols

	// Force terminal wrap when printed width is an exact multiple of cols.
	if endingCol == 0 && printedCells > 0 {
		if _, err := fmt.Fprint(e.out, carriageReturnLF); err != nil {
			return err
		}
	}

	// Move from end position (at totalRow,totalCol) to target
	up := endingRow - cursorRow
	if up > 0 {
		if _, err := fmt.Fprintf(e.out, cursorUpFmt, up); err != nil {
			return err
		}
	}
	if endingCol > cursorCol {
		if _, err := fmt.Fprintf(e.out, cursorLeftFmt, endingCol-cursorCol); err != nil {
			return err
		}
	} else if cursorCol > endingCol {
		if _, err := fmt.Fprintf(e.out, cursorRightFmt, cursorCol-endingCol); err != nil {
			return err
		}
	}

	// Save printedRows for next clearing and the cursor row we positioned to
	printedRows := printedCells / cols
	if endingCol != 0 {
		printedRows++
	}
	if printedRows <= 0 {
		printedRows = 1
	}
	e.lastRows = printedRows
	e.lastCursorRow = cursorRow
	return nil
}

func (e *Editor) clearScreen() {
	fmt.Fprint(e.out, clearScreenAndHome)
}

// ensureSize makes a best effort to fetch size from stdout if available, falling back to stdin;
// otherwise default.
func (e *Editor) ensureSize() {
	type fder interface{ Fd() uintptr }

	prev := e.cols

	try := func(w any) (ok bool) {
		f, ok := w.(fder)
		if !ok {
			return false
		}
		if c, _ := GetTerminalSize(int(f.Fd())); c > 0 {
			e.cols = c
			return true
		}
		return false
	}

	if try(e.out) {
		return
	} else if try(e.in) {
		return
	}

	if prev > 0 {
		e.cols = prev
	} else {
		e.cols = 80
	}
}
