package ioline

import (
	"context"
	"errors"
	"os"

	"github.com/midsbie/fdpoll"
)

// KeyKind describes the semantic kind of a key event.
type KeyKind int

const (
	KeyUnknown KeyKind = iota
	KeyRune
	KeyEnter
	KeyBackspace
	KeyDelete
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyHome
	KeyEnd
	KeyCtrlL
	KeyCtrlD
	KeyCtrlK
	KeyCtrlU
)

// Key represents a single input event after decoding sequences.
type Key struct {
	Kind  KeyKind
	Rune  rune // only set when Kind == KeyRune
	Alt   bool // true if Meta
	Ctrl  bool
	Shift bool
}

// Reader decodes bytes from r into Keys.
type Reader struct {
	src ByteSource
}

type ByteSource interface {
	ReadByte(ctx context.Context) (byte, error)
	Peek(n int) ([]byte, error)
	Close() error
}

func NewReader(f *os.File) (*Reader, error) {
	src, err := fdpoll.NewReader(f)
	if err != nil {
		return nil, err
	}
	return &Reader{src: src}, nil
}

func NewWithSource(src ByteSource) *Reader { return &Reader{src: src} }

// ReadKey reads and decodes the next key event.
func (rd *Reader) ReadKey(ctx context.Context) (Key, error) {
	if err := ctx.Err(); err != nil {
		return Key{}, err
	}

	b, err := rd.src.ReadByte(ctx)
	if err != nil {
		return Key{}, err
	}

	switch b {
	// Enter: CR, handling CRLF variation
	case '\r':
		// If CR is immediately followed by LF already buffered, consume the LF.
		if peek, _ := rd.src.Peek(1); len(peek) == 1 && peek[0] == '\n' {
			_, _ = rd.src.ReadByte(ctx)
		}
		fallthrough

	// Enter: LF
	case '\n':
		return Key{Kind: KeyEnter}, nil

	// ESC sequence (Alt or CSI)
	case 0x1b:
		next, err := rd.src.ReadByte(ctx)
		if err != nil {
			// Cancellation or EOF -> propagate; do not turn into bare ESC on cancel.
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return Key{}, err
			}
			// bare ESC
			return Key{Kind: KeyRune, Rune: 0x1b}, nil
		}

		switch next {
		case '[': // CSI sequence
			return rd.readCSI(ctx)
		case 'O': // xterm/home/end alternative
			bb, err := rd.src.ReadByte(ctx)
			if err != nil {
				return Key{}, err
			}

			switch bb {
			case 'H':
				return Key{Kind: KeyHome}, nil
			case 'F':
				return Key{Kind: KeyEnd}, nil
			case 'A':
				return Key{Kind: KeyUp}, nil
			case 'B':
				return Key{Kind: KeyDown}, nil
			case 'C':
				return Key{Kind: KeyRight}, nil
			case 'D':
				return Key{Kind: KeyLeft}, nil
			default:
				return Key{Kind: KeyUnknown}, nil
			}
		default:
			// Alt modified char or DEL
			if next == 0x7f { // DEL
				return Key{Kind: KeyBackspace, Alt: true}, nil
			}
			// Decode as rune for typical M-<char>
			return Key{Kind: KeyRune, Rune: rune(next), Alt: true}, nil
		}
	}

	// Control keys
	switch b {
	case 0x01: // C-a
		return Key{Kind: KeyHome}, nil
	case 0x05: // C-e
		return Key{Kind: KeyEnd}, nil
	case 0x02: // C-b
		return Key{Kind: KeyLeft}, nil
	case 0x06: // C-f
		return Key{Kind: KeyRight}, nil
	case 0x0c: // C-l
		return Key{Kind: KeyCtrlL}, nil
	case 0x04: // C-d
		return Key{Kind: KeyCtrlD}, nil
	case 0x7f, 0x08: // DEL or BS -> backspace
		return Key{Kind: KeyBackspace}, nil
	case 0x0b: // C-k
		return Key{Kind: KeyCtrlK}, nil
	case 0x15: // C-u
		return Key{Kind: KeyCtrlU}, nil
	}

	// Printable byte -> rune
	return Key{Kind: KeyRune, Rune: rune(b)}, nil
}

func (rd *Reader) Close() error {
	return rd.src.Close()
}

func (rd *Reader) readCSI(ctx context.Context) (Key, error) {
	// Parse CSI sequences of the form:
	//   ESC [ <params separated by ';'> <final>
	// We care about arrows (A,B,C,D), home/end (H,F), and tilde-based (e.g., 3~ for Delete)
	params := make([]int, 0, 3)
	cur := 0
	haveParam := false
	for {
		b, err := rd.src.ReadByte(ctx)
		if err != nil {
			return Key{}, err
		}
		if b >= '0' && b <= '9' {
			cur = cur*10 + int(b-'0')
			haveParam = true
			continue
		}
		if b == ';' {
			if haveParam {
				params = append(params, cur)
				cur = 0
				haveParam = false
			} else {
				// empty param, treat as 0
				params = append(params, 0)
			}
			continue
		}

		// finalize current param if any
		if haveParam {
			params = append(params, cur)
		}

		// Determine modifiers
		mod := 0
		if len(params) >= 2 {
			mod = params[len(params)-1]
		}
		// Map modifier number to flags
		// 2: Shift, 3: Alt, 4: Shift+Alt, 5: Ctrl, 6: Ctrl+Shift, 7: Alt+Ctrl, 8: Alt+Ctrl+Shift
		key := Key{}
		switch mod {
		case 2:
			key.Shift = true
		case 3:
			key.Alt = true
		case 4:
			key.Shift, key.Alt = true, true
		case 5:
			key.Ctrl = true
		case 6:
			key.Ctrl, key.Shift = true, true
		case 7:
			key.Ctrl, key.Alt = true, true
		case 8:
			key.Ctrl, key.Alt, key.Shift = true, true, true
		}

		switch b {
		case 'A':
			key.Kind = KeyUp
			return key, nil
		case 'B':
			key.Kind = KeyDown
			return key, nil
		case 'C':
			key.Kind = KeyRight
			return key, nil
		case 'D':
			key.Kind = KeyLeft
			return key, nil
		case 'H':
			key.Kind = KeyHome
			return key, nil
		case 'F':
			key.Kind = KeyEnd
			return key, nil
		case '~':
			// Tilde-based sequences like 1~, 3~, 4~, 7~, 8~
			n := 0
			if len(params) > 0 {
				n = params[0]
			}
			switch n {
			case 1, 7: // Home variations
				key.Kind = KeyHome
				return key, nil
			case 4, 8: // End variations
				key.Kind = KeyEnd
				return key, nil
			case 3: // Delete
				key.Kind = KeyDelete
				return key, nil
			default:
				return Key{Kind: KeyUnknown}, nil
			}
		default:
			// unknown final
			return Key{Kind: KeyUnknown}, nil
		}
	}
}
