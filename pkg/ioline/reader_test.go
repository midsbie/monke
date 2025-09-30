package ioline

import (
    "bytes"
    "context"
    "errors"
    "io"
    "os"
    "runtime"
    "strings"
    "testing"
    "time"

    "golang.org/x/sys/unix"
)

func withReader(t *testing.T) (*Reader, *os.File, func()) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	rd, err := NewReader(r)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	cleanup := func() {
		rd.Close()
		r.Close()
		w.Close()
	}
	return rd, w, cleanup
}

func ctxT(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), time.Second)
}

func TestNewReader_CreatesSelfPipe(t *testing.T) {
    r, w, err := os.Pipe()
    if err != nil {
        t.Fatalf("os.Pipe: %v", err)
    }
    defer r.Close()
    defer w.Close()

    rd, err := NewReader(r)
    if err != nil {
        t.Fatalf("NewReader: %v", err)
    }
    defer rd.Close()

    // Write a simple byte and ensure ReadKey decodes it as a rune.
    if _, err := w.Write([]byte{'x'}); err != nil {
        t.Fatalf("write: %v", err)
    }
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyRune || k.Rune != 'x' {
		t.Fatalf("unexpected key: %+v", k)
	}
}

func TestClose_Idempotent(t *testing.T) {
	r, _, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer r.Close()

	rd, err := NewReader(r)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	if err := rd.Close(); err != nil {
		t.Fatalf("Close (1): %v", err)
	}
	if err := rd.Close(); err != nil {
		t.Fatalf("Close (2): %v", err)
	}
}

func TestClose_DoesNotCloseInputFD(t *testing.T) {
    r, w, err := os.Pipe()
    if err != nil {
        t.Fatalf("os.Pipe: %v", err)
    }
    defer r.Close()
    defer w.Close()

    rd, err := NewReader(r)
    if err != nil {
        t.Fatalf("NewReader: %v", err)
    }

    // Close the Reader; it should NOT close rd.f.
    if err := rd.Close(); err != nil {
        t.Fatalf("Close: %v", err)
    }

    // Write a byte to the input fd and ensure it's readable.
    if _, err := w.Write([]byte{'z'}); err != nil {
        t.Fatalf("write: %v", err)
    }

    // Poll the input fd for readability.
    pfd := []unix.PollFd{{Fd: int32(r.Fd()), Events: unix.POLLIN}}
    n, err := unix.Poll(pfd, 200 /* ms */)
    if err != nil {
        t.Fatalf("unix.Poll: %v", err)
    }
    if n == 0 || pfd[0].Revents&unix.POLLIN == 0 {
        t.Fatalf("expected input fd to be readable, revents=%#x", pfd[0].Revents)
    }

    // Confirm we can still read from the original file.
    var got [1]byte
    if _, err := r.Read(got[:]); err != nil {
        t.Fatalf("read r: %v", err)
    }
    if got[0] != 'z' {
        t.Fatalf("unexpected byte read: got %q", got[0])
    }
}

// Validate ErrInvalidReader via Editor path (non-*os.File input).
func TestInvalidReader_ErrInvalidReader(t *testing.T) {
    ed := NewEditor(bytes.NewReader(nil), io.Discard)
    ctx := context.Background()
    if _, err := ed.ReadLine(ctx, "> "); err != ErrInvalidReader {
        t.Fatalf("expected ErrInvalidReader, got %v", err)
    }
}

func TestWaitReadable_InputFdClosed_ErrPollInputError(t *testing.T) {
    r, w, err := os.Pipe()
    if err != nil {
        t.Fatalf("os.Pipe: %v", err)
    }
	// Ensure both ends are closed to avoid FD leaks.
	defer r.Close()
	defer w.Close()

	rd, err := NewReader(r)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()

    // Close the underlying read fd number (not the writer).
    // This makes the descriptor invalid (POLLNVAL/EBADF) for subsequent reads.
    if err := unix.Close(int(r.Fd())); err != nil {
        t.Fatalf("unix.Close: %v", err)
    }

    ctx, cancel := context.WithTimeout(context.Background(), time.Second)
    defer cancel()
    if _, err := rd.ReadKey(ctx); err == nil {
        t.Fatalf("expected an error after closing input fd, got nil")
    }
}

// --- Basic decoding ---

func TestPrintableRune(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	if _, err := w.Write([]byte{'a'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyRune || k.Rune != 'a' {
		t.Fatalf("unexpected key: %+v", k)
	}
}

func TestEnter_LF(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	if _, err := w.Write([]byte{'\n'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyEnter {
		t.Fatalf("expected Enter, got %+v", k)
	}
}

func TestEnter_CR(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	if _, err := w.Write([]byte{'\r'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyEnter {
		t.Fatalf("expected Enter, got %+v", k)
	}
}

func TestEnter_CRLF_Coalesced(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	if _, err := w.Write([]byte{'\r', '\n'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyEnter {
		t.Fatalf("expected Enter, got %+v", k)
	}
	// Next read should block until data; ensure it times out and returns ctx error.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel2()
	if _, err := rd.ReadKey(ctx2); err == nil {
		t.Fatalf("expected context deadline after coalesced CRLF, got nil")
	} else if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}

func TestEnter_CRThenLaterLF_NotCoalesced(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	// First write CR and read Enter
	if _, err := w.Write([]byte{'\r'}); err != nil {
		t.Fatalf("write CR: %v", err)
	}
	ctx1, cancel1 := ctxT(t)
	defer cancel1()
	k1, err := rd.ReadKey(ctx1)
	if err != nil {
		t.Fatalf("ReadKey (CR): %v", err)
	}
	if k1.Kind != KeyEnter {
		t.Fatalf("expected Enter for CR, got %+v", k1)
	}

	// Later write LF and read another Enter
	if _, err := w.Write([]byte{'\n'}); err != nil {
		t.Fatalf("write LF: %v", err)
	}
	ctx2, cancel2 := ctxT(t)
	defer cancel2()
	k2, err := rd.ReadKey(ctx2)
	if err != nil {
		t.Fatalf("ReadKey (LF): %v", err)
	}
	if k2.Kind != KeyEnter {
		t.Fatalf("expected Enter for LF, got %+v", k2)
	}
}

func TestBackspace_DEL_and_BS(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	// DEL -> backspace
	if _, err := w.Write([]byte{0x7f}); err != nil {
		t.Fatalf("write DEL: %v", err)
	}
	ctx1, cancel1 := ctxT(t)
	defer cancel1()
	k1, err := rd.ReadKey(ctx1)
	if err != nil {
		t.Fatalf("ReadKey DEL: %v", err)
	}
	if k1.Kind != KeyBackspace {
		t.Fatalf("expected Backspace for DEL, got %+v", k1)
	}

	// BS -> backspace
	if _, err := w.Write([]byte{0x08}); err != nil {
		t.Fatalf("write BS: %v", err)
	}
	ctx2, cancel2 := ctxT(t)
	defer cancel2()
	k2, err := rd.ReadKey(ctx2)
	if err != nil {
		t.Fatalf("ReadKey BS: %v", err)
	}
	if k2.Kind != KeyBackspace {
		t.Fatalf("expected Backspace for BS, got %+v", k2)
	}
}

func TestControlMappings(t *testing.T) {
	cases := []struct {
		b    byte
		kind KeyKind
	}{
		{0x01, KeyHome},  // C-a
		{0x05, KeyEnd},   // C-e
		{0x02, KeyLeft},  // C-b
		{0x06, KeyRight}, // C-f
		{0x0c, KeyCtrlL}, // C-l
		{0x04, KeyCtrlD}, // C-d
		{0x0b, KeyCtrlK}, // C-k
		{0x15, KeyCtrlU}, // C-u
	}

	rd, w, done := withReader(t)
	defer done()

	for i, c := range cases {
		if _, err := w.Write([]byte{c.b}); err != nil {
			t.Fatalf("case %d write: %v", i, err)
		}
		ctx, cancel := ctxT(t)
		k, err := rd.ReadKey(ctx)
		cancel()
		if err != nil {
			t.Fatalf("case %d ReadKey: %v", i, err)
		}
		if k.Kind != c.kind {
			t.Fatalf("case %d: expected %v, got %+v", i, c.kind, k)
		}
	}
}

func TestEOF_NoData(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	rd, err := NewReader(r)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	// Close writer without writing.
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	ctx, cancel := ctxT(t)
	defer cancel()
	_, err = rd.ReadKey(ctx)
	if err != io.EOF {
		t.Fatalf("expected io.EOF, got %v", err)
	}

	rd.Close()
	r.Close()
}

// --- ESC and ALT ---

func TestAltModifiedRune(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	if _, err := w.Write([]byte{0x1b, 'x'}); err != nil { // ESC 'x'
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyRune || k.Rune != 'x' || !k.Alt {
		t.Fatalf("expected Alt-x rune, got %+v", k)
	}
}

func TestAltBackspace(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	if _, err := w.Write([]byte{0x1b, 0x7f}); err != nil { // ESC DEL
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyBackspace || !k.Alt {
		t.Fatalf("expected Alt-Backspace, got %+v", k)
	}
}

func TestBareESC_OnEOF(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	if _, err := w.Write([]byte{0x1b}); err != nil { // ESC
		t.Fatalf("write: %v", err)
	}
	// Close writer so second byte is EOF.
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyRune || k.Rune != 0x1b {
		t.Fatalf("expected bare ESC rune, got %+v", k)
	}
}

func TestESC_ThenCancel_PropagatesContext(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	// Write only ESC so reader waits for next byte.
	if _, err := w.Write([]byte{0x1b}); err != nil {
		t.Fatalf("write: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel shortly after to ensure the second read blocks and then wakes.
	go func() {
		time.Sleep(75 * time.Millisecond)
		cancel()
	}()

	if _, err := rd.ReadKey(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

// --- CSI sequences ---

func TestCSI_Arrows_NoParams(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	cases := []struct {
		final byte
		kind  KeyKind
	}{
		{'A', KeyUp},
		{'B', KeyDown},
		{'C', KeyRight},
		{'D', KeyLeft},
	}
	for i, c := range cases {
		seq := []byte{0x1b, '[', c.final}
		if _, err := w.Write(seq); err != nil {
			t.Fatalf("case %d write: %v", i, err)
		}
		ctx, cancel := ctxT(t)
		k, err := rd.ReadKey(ctx)
		cancel()
		if err != nil {
			t.Fatalf("case %d ReadKey: %v", i, err)
		}
		if k.Kind != c.kind {
			t.Fatalf("case %d expected %v, got %+v", i, c.kind, k)
		}
	}
}

func TestCSI_HomeEnd_HF(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	if _, err := w.Write([]byte{0x1b, '[', 'H'}); err != nil {
		t.Fatalf("write H: %v", err)
	}
	ctx, cancel := ctxT(t)
	k, err := rd.ReadKey(ctx)
	cancel()
	if err != nil || k.Kind != KeyHome {
		t.Fatalf("expected Home, got %v %+v", err, k)
	}

	if _, err := w.Write([]byte{0x1b, '[', 'F'}); err != nil {
		t.Fatalf("write F: %v", err)
	}
	ctx2, cancel2 := ctxT(t)
	k, err = rd.ReadKey(ctx2)
	cancel2()
	if err != nil || k.Kind != KeyEnd {
		t.Fatalf("expected End, got %v %+v", err, k)
	}
}

func TestCSI_Tilde_Delete(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	if _, err := w.Write([]byte{0x1b, '[', '3', '~'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyDelete {
		t.Fatalf("expected Delete, got %+v", k)
	}
}

func TestCSI_Tilde_HomeEnd_Variants(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	// Home variants 1~, 7~
	for _, p := range []byte{'1', '7'} {
		if _, err := w.Write([]byte{0x1b, '[', p, '~'}); err != nil {
			t.Fatalf("write home %q: %v", p, err)
		}
		ctx, cancel := ctxT(t)
		k, err := rd.ReadKey(ctx)
		cancel()
		if err != nil || k.Kind != KeyHome {
			t.Fatalf("home variant %q: got %v %+v", p, err, k)
		}
	}
	// End variants 4~, 8~
	for _, p := range []byte{'4', '8'} {
		if _, err := w.Write([]byte{0x1b, '[', p, '~'}); err != nil {
			t.Fatalf("write end %q: %v", p, err)
		}
		ctx, cancel := ctxT(t)
		k, err := rd.ReadKey(ctx)
		cancel()
		if err != nil || k.Kind != KeyEnd {
			t.Fatalf("end variant %q: got %v %+v", p, err, k)
		}
	}
}

func TestCSI_UnknownFinal_YieldsUnknown(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()
	if _, err := w.Write([]byte{0x1b, '[', '1', '2', '3', 'X'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyUnknown {
		t.Fatalf("expected Unknown, got %+v", k)
	}
}

func TestCSI_Modifiers_Matrix(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	finals := []struct {
		b    byte
		kind KeyKind
	}{{'A', KeyUp}, {'B', KeyDown}, {'C', KeyRight}, {'D', KeyLeft}, {'H', KeyHome}, {'F', KeyEnd}}

	type flags struct{ shift, alt, ctrl bool }
	expect := map[int]flags{
		2: {shift: true},
		3: {alt: true},
		4: {shift: true, alt: true},
		5: {ctrl: true},
		6: {ctrl: true, shift: true},
		7: {ctrl: true, alt: true},
		8: {ctrl: true, alt: true, shift: true},
	}

	for m, fl := range expect {
		for _, f := range finals {
			// ESC [ 1 ; m <final>
			seq := []byte{0x1b, '[', '1', ';', byte('0' + m)}
			seq = append(seq, f.b)
			if _, err := w.Write(seq); err != nil {
				t.Fatalf("write m=%d final=%c: %v", m, f.b, err)
			}
			ctx, cancel := ctxT(t)
			k, err := rd.ReadKey(ctx)
			cancel()
			if err != nil {
				t.Fatalf("ReadKey m=%d final=%c: %v", m, f.b, err)
			}
			if k.Kind != f.kind {
				t.Fatalf("kind mismatch m=%d final=%c: got %+v", m, f.b, k)
			}
			if k.Shift != fl.shift || k.Alt != fl.alt || k.Ctrl != fl.ctrl {
				t.Fatalf("flags mismatch m=%d final=%c: got shift=%v alt=%v ctrl=%v", m, f.b, k.Shift, k.Alt, k.Ctrl)
			}
		}
	}
}

// --- SS3 (ESC O ...) sequences ---

func TestSS3_O_ArrowsAndHomeEnd(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	cases := []struct {
		final byte
		kind  KeyKind
	}{
		{'A', KeyUp},
		{'B', KeyDown},
		{'C', KeyRight},
		{'D', KeyLeft},
		{'H', KeyHome},
		{'F', KeyEnd},
	}

	for i, c := range cases {
		seq := []byte{0x1b, 'O', c.final}
		if _, err := w.Write(seq); err != nil {
			t.Fatalf("case %d write: %v", i, err)
		}
		ctx, cancel := ctxT(t)
		k, err := rd.ReadKey(ctx)
		cancel()
		if err != nil {
			t.Fatalf("case %d ReadKey: %v", i, err)
		}
		if k.Kind != c.kind {
			t.Fatalf("case %d expected %v, got %+v", i, c.kind, k)
		}
	}
}

func TestSS3_O_Unknown(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	if _, err := w.Write([]byte{0x1b, 'O', 'Z'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	k, err := rd.ReadKey(ctx)
	if err != nil {
		t.Fatalf("ReadKey: %v", err)
	}
	if k.Kind != KeyUnknown {
		t.Fatalf("expected Unknown, got %+v", k)
	}
}

// --- Buffered-path correctness ---

func TestBufferedShortCircuit(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	// Write two bytes in one write so both are buffered by rd.br.
	if _, err := w.Write([]byte{'a', 'b'}); err != nil {
		t.Fatalf("write: %v", err)
	}

	// First read with generous timeout.
	ctx1, cancel1 := ctxT(t)
	defer cancel1()
	k1, err := rd.ReadKey(ctx1)
	if err != nil {
		t.Fatalf("first ReadKey: %v", err)
	}
	if k1.Kind != KeyRune || k1.Rune != 'a' {
		t.Fatalf("first key unexpected: %+v", k1)
	}

	// Second read should not block because the second byte is already buffered.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 75*time.Millisecond)
	defer cancel2()
	k2, err := rd.ReadKey(ctx2)
	if err != nil {
		t.Fatalf("second ReadKey should not block; got %v", err)
	}
	if k2.Kind != KeyRune || k2.Rune != 'b' {
		t.Fatalf("second key unexpected: %+v", k2)
	}
}

// --- Post-Close behavior ---

func TestReadKey_AfterClose_ReturnsError(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer r.Close()
	defer w.Close()

	rd, err := NewReader(r)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	if err := rd.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	ctx, cancel := ctxT(t)
	defer cancel()
    if _, err := rd.ReadKey(ctx); err == nil {
        t.Fatalf("expected non-nil error after Close, got nil")
    }
}

// --- Cancellation, wake pipe, and drains (race-focus) ---

func TestReadKey_BlocksUntilInputOrCancel(t *testing.T) {
	rd, _, done := withReader(t)
	defer done()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := rd.ReadKey(ctx)
		errCh <- err
	}()

	time.Sleep(30 * time.Millisecond)
	cancel()
	cancelAt := time.Now()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		latency := time.Since(cancelAt)
		if latency > 150*time.Millisecond {
			t.Fatalf("cancel-to-return latency too high: %v (total=%v)", latency, time.Since(start))
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("ReadKey did not unblock after cancel")
	}
}

func TestCancel_DoesNotLeakWakeBytesIntoStream(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := rd.ReadKey(ctx)
		errCh <- err
	}()

	time.Sleep(30 * time.Millisecond)
	cancel()
	if err := <-errCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if _, err := w.Write([]byte{'z'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx2, cancel2 := ctxT(t)
	defer cancel2()
	k, err := rd.ReadKey(ctx2)
	if err != nil {
		t.Fatalf("ReadKey after cancel: %v", err)
	}
	if k.Kind != KeyRune || k.Rune != 'z' {
		t.Fatalf("unexpected key after cancel: %+v", k)
	}
}

func TestCancelThenClose_RaceFree(t *testing.T) {
	rd, _, done := withReader(t)
	defer done()

	for i := range 100 {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		errCh := make(chan error, 1)
		go func() {
			_, err := rd.ReadKey(ctx)
			errCh <- err
		}()

		// Alternate order without randomness.
		if i%2 == 0 {
			cancel()
			_ = rd.Close()
		} else {
			_ = rd.Close()
			cancel()
		}

        select {
        case err := <-errCh:
            if !(errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "reader closed")) {
                t.Fatalf("iteration %d: unexpected error %v", i, err)
            }
        case <-time.After(700 * time.Millisecond):
            t.Fatalf("iteration %d: ReadKey did not return", i)
        }

		// Recreate reader for next iteration (Close() shut wake pipe).
		if i != 99 {
			r2, _, err := os.Pipe()
			if err != nil {
				t.Fatalf("os.Pipe: %v", err)
			}
			rd2, err := NewReader(r2)
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}
			// Swap into rd for subsequent iterations.
			*rd = *rd2
		}
	}
}

func TestMultipleCancels_DrainWakeFully(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	// First canceled call.
	ctx1, cancel1 := context.WithCancel(context.Background())
	cancel1()
	if _, err := rd.ReadKey(ctx1); !errors.Is(err, context.Canceled) {
		t.Fatalf("first canceled ReadKey: %v", err)
	}

	// Second canceled call.
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if _, err := rd.ReadKey(ctx2); !errors.Is(err, context.Canceled) {
		t.Fatalf("second canceled ReadKey: %v", err)
	}

	// Now a normal key should read cleanly (wake pipe drained).
	if _, err := w.Write([]byte{'x'}); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx3, cancel3 := ctxT(t)
	defer cancel3()
	k, err := rd.ReadKey(ctx3)
	if err != nil {
		t.Fatalf("ReadKey after cancels: %v", err)
	}
	if k.Kind != KeyRune || k.Rune != 'x' {
		t.Fatalf("unexpected key after cancels: %+v", k)
	}
}

// Removed wake-pipe specific test: wake pipe is no longer used with fdpoll.

func TestDeadlineComputation_ShortDeadline(t *testing.T) {
	rd, _, done := withReader(t)
	defer done()

	dl := 40 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), dl)
	defer cancel()
	start := time.Now()
	_, err := rd.ReadKey(ctx)
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	if elapsed > 2*dl+20*time.Millisecond {
		t.Fatalf("deadline path too slow: elapsed %v (dl=%v)", elapsed, dl)
	}
}

func TestWaitReadable_ReturnsOnInputFD_POLLHUP(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	rd, err := NewReader(r)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	// Close writer to cause POLLHUP on reader.
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	ctx, cancel := ctxT(t)
	defer cancel()
	_, err = rd.ReadKey(ctx)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF, got %v", err)
	}

	rd.Close()
	r.Close()
}

func TestHelperGoroutine_ExitsOnFastPath(t *testing.T) {
	rd, w, done := withReader(t)
	defer done()

	base := runtime.NumGoroutine()

	for range 50 {
		if _, err := w.Write([]byte{'q'}); err != nil {
			t.Fatalf("write: %v", err)
		}
		ctx, cancel := ctxT(t)
		k, err := rd.ReadKey(ctx)
		cancel()
		if err != nil {
			t.Fatalf("ReadKey: %v", err)
		}
		if k.Kind != KeyRune || k.Rune != 'q' {
			t.Fatalf("unexpected key: %+v", k)
		}
	}

	time.Sleep(50 * time.Millisecond) // allow any helpers to exit
	now := runtime.NumGoroutine()
	if diff := now - base; diff > 5 {
		t.Fatalf("goroutine leak suspected: base=%d now=%d", base, now)
	}
}
