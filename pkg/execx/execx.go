package execx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

type Mode int

const (
	// Combine merges stdout+stderr into a single ordered stream via one pipe (best effort ordering).
	Combine Mode = iota
	// Split captures stdout and stderr separately.
	Split
)

const (
	DefaultMaxCaptureB = 512 << 10 // 512 KiB
	ErrPrefixTruncated = "\n\n[output truncated]"
)

type Spec struct {
	Prog string   // required
	Args []string // optional

	Dir string   // working directory; empty = current
	Env []string // if nil, inherit; if non-nil, exact environment

	Mode            Mode
	MaxCaptureBytes int  // 0 => DefaultMaxCaptureB
	KillProcessGrp  bool // if true on Unix: kill process group on timeout
}

type Result struct {
	ExitCode   int
	TimedOut   bool
	Combined   string // filled when Mode=Combine
	Stdout     string // filled when Mode=Split
	Stderr     string // filled when Mode=Split
	StartedAt  time.Time
	FinishedAt time.Time
	Duration   time.Duration
	Command    string // printable command line
}

type capState struct {
	buf       bytes.Buffer
	truncated bool
}

// RunShell executes a shell script with explicit shell semantics.
// It wraps the script in `sh -c` and delegates to Run.
// The opt function can configure Dir, Env, Mode, Timeout, MaxCaptureBytes, and KillProcessGrp.
func RunShell(ctx context.Context, script string, opt func(*Spec)) (Result, error) {
	if runtime.GOOS == "windows" {
		return Result{}, fmt.Errorf("shell mode not supported on %s", runtime.GOOS)
	}

	s := Spec{
		Prog:           "sh",
		Args:           []string{"-c", script},
		Mode:           Combine,
		KillProcessGrp: true,
	}

	if opt != nil {
		opt(&s)
	}

	res, err := Run(ctx, s)
	// Override Command to show the script instead of "sh -c script"
	res.Command = script
	return res, err
}

func Run(ctx context.Context, s Spec) (Result, error) {
	res := Result{}
	if s.MaxCaptureBytes <= 0 {
		s.MaxCaptureBytes = DefaultMaxCaptureB
	}
	if s.Mode != Combine && s.Mode != Split {
		s.Mode = Combine
	}

	// Build *exec.Cmd
	if s.Prog == "" {
		return res, fmt.Errorf("invalid spec: empty Prog")
	}

	cmd := exec.CommandContext(ctx, s.Prog, s.Args...)
	res.Command = strings.TrimSpace(strings.Join(append([]string{s.Prog}, s.Args...), " "))

	cmd.Dir = s.Dir
	if s.Env != nil {
		cmd.Env = s.Env
	}

	// Process group for cooperative kill on timeout (Unix only).
	if s.KillProcessGrp && runtime.GOOS != "windows" {
		if cmd.SysProcAttr == nil {
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		} else {
			cmd.SysProcAttr.Setpgid = true
		}
	}

	capCombined := capState{}
	capStdout := capState{}
	capStderr := capState{}

	// Start capture plumbing
	var (
		closeW func()
		err    error
	)
	switch s.Mode {
	case Combine:
		// Single pipe; both FDs write to the same writer => best ordering fidelity.
		pr, pw, e := os.Pipe()
		if e != nil {
			return res, e
		}
		cmd.Stdout = pw
		cmd.Stderr = pw

		done := make(chan struct{})
		go func() {
			defer close(done)
			copyWithLimit(&capCombined, pr, s.MaxCaptureBytes)
			_ = pr.Close()
		}()
		closeW = func() { _ = pw.Close() }

		res.StartedAt = time.Now()
		err = cmd.Start()
		if err != nil {
			_ = pr.Close()
			_ = pw.Close()
			return res, err
		}
		// Parent must not hold a writer; close immediately after Start so EOF propagates correctly.
		closeW()

		waitErr := waitWithTimeout(ctx, cmd)
		res.FinishedAt = time.Now()
		res.Duration = res.FinishedAt.Sub(res.StartedAt)

		<-done // ensure reader finished
		if waitErr != nil {
			if errors.Is(waitErr, context.DeadlineExceeded) {
				res.TimedOut = true
				if s.KillProcessGrp && runtime.GOOS != "windows" && cmd.Process != nil {
					_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				}
			}
			res.ExitCode = exitCodeOf(waitErr)
			res.Combined = capCombined.buf.String()
			if capCombined.truncated {
				res.Combined += ErrPrefixTruncated
			}
			return res, waitErr
		}

		res.ExitCode = 0
		res.Combined = capCombined.buf.String()
		if capCombined.truncated {
			res.Combined += ErrPrefixTruncated
		}
		return res, nil

	case Split:
		stdoutR, stdoutW, e1 := os.Pipe()
		if e1 != nil {
			return res, e1
		}
		stderrR, stderrW, e2 := os.Pipe()
		if e2 != nil {
			_ = stdoutR.Close()
			_ = stdoutW.Close()
			return res, e2
		}
		cmd.Stdout = stdoutW
		cmd.Stderr = stderrW

		doneOut := make(chan struct{})
		doneErr := make(chan struct{})

		go func() {
			defer close(doneOut)
			copyWithLimit(&capStdout, stdoutR, s.MaxCaptureBytes)
			_ = stdoutR.Close()
		}()
		go func() {
			defer close(doneErr)
			copyWithLimit(&capStderr, stderrR, s.MaxCaptureBytes)
			_ = stderrR.Close()
		}()

		closeW = func() { _ = stdoutW.Close(); _ = stderrW.Close() }

		res.StartedAt = time.Now()
		err = cmd.Start()
		if err != nil {
			_ = stdoutR.Close()
			_ = stdoutW.Close()
			_ = stderrR.Close()
			_ = stderrW.Close()
			return res, err
		}
		closeW()

		waitErr := waitWithTimeout(ctx, cmd)
		res.FinishedAt = time.Now()
		res.Duration = res.FinishedAt.Sub(res.StartedAt)

		<-doneOut
		<-doneErr

		if waitErr != nil {
			if errors.Is(waitErr, context.DeadlineExceeded) {
				res.TimedOut = true
				if s.KillProcessGrp && runtime.GOOS != "windows" && cmd.Process != nil {
					_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				}
			}
			res.ExitCode = exitCodeOf(waitErr)
			res.Stdout = capStdout.buf.String()
			res.Stderr = capStderr.buf.String()
			if capStdout.truncated {
				res.Stdout += ErrPrefixTruncated
			}
			if capStderr.truncated {
				res.Stderr += ErrPrefixTruncated
			}
			return res, waitErr
		}

		res.ExitCode = 0
		res.Stdout = capStdout.buf.String()
		res.Stderr = capStderr.buf.String()
		if capStdout.truncated {
			res.Stdout += ErrPrefixTruncated
		}
		if capStderr.truncated {
			res.Stderr += ErrPrefixTruncated
		}
		return res, nil
	}

	return Result{}, fmt.Errorf("unhandled mode %d", s.Mode)
}

func copyWithLimit(cs *capState, r io.Reader, max int) {
	if max <= 0 {
		_, _ = io.Copy(&cs.buf, r)
		return
	}
	n, _ := io.CopyN(&cs.buf, r, int64(max))
	if n == int64(max) {
		cs.truncated = true
		_, _ = io.Copy(io.Discard, r) // drain to avoid blocking the child
	}
}

func waitWithTimeout(ctx context.Context, cmd *exec.Cmd) error {
	err := cmd.Wait()
	if err == nil {
		return nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return err
}

func exitCodeOf(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return -1
	}
	return -1
}
