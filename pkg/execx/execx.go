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
	Combine Mode = iota
	Split
)

const (
	DefaultMaxCaptureB = 512 << 10 // 512 KiB
	ErrPrefixTruncated = "\n\n[output truncated]"
)

type Spec struct {
	Prog string
	Args []string

	Dir string
	Env []string

	Mode            Mode
	MaxCaptureBytes int
	KillProcessGrp  bool
}

type Result struct {
	ExitCode   int
	TimedOut   bool
	Combined   string
	Stdout     string
	Stderr     string
	StartedAt  time.Time
	FinishedAt time.Time
	Duration   time.Duration
	Command    string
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
	var res Result

	if s.Prog == "" {
		return res, fmt.Errorf("invalid spec: empty Prog")
	}
	if s.Mode != Combine && s.Mode != Split {
		s.Mode = Combine
	}
	if s.MaxCaptureBytes <= 0 {
		s.MaxCaptureBytes = DefaultMaxCaptureB
	}

	// Build *exec.Cmd
	cmd := exec.CommandContext(ctx, s.Prog, s.Args...)
	res.Command = strings.TrimSpace(strings.Join(append([]string{s.Prog}, s.Args...), " "))
	cmd.Dir = s.Dir
	if s.Env != nil {
		cmd.Env = s.Env
	}
	if s.KillProcessGrp && runtime.GOOS != "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}

	// Wire capture plumbing
	closeW, finalize, err := plumbCapture(cmd, s.Mode, s.MaxCaptureBytes)
	if err != nil {
		return res, err
	}

	// Start
	res.StartedAt = time.Now()
	if err := cmd.Start(); err != nil {
		closeW()
		finalize(&res)
		return res, err
	}

	// Parent must not hold writers, otherwise readers never see EOF.
	closeW()

	// Wait, respecting timeout via ctx.
	waitErr := waitWithTimeout(ctx, cmd)

	res.FinishedAt = time.Now()
	res.Duration = res.FinishedAt.Sub(res.StartedAt)

	// Timeout handling + cooperative kill
	if waitErr != nil && errors.Is(waitErr, context.DeadlineExceeded) {
		res.TimedOut = true
		if s.KillProcessGrp && runtime.GOOS != "windows" && cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}

	// Finalize buffers into Result
	finalize(&res)

	// Exit code and error return
	if waitErr != nil {
		res.ExitCode = exitCodeOf(waitErr)
		return res, waitErr
	}

	res.ExitCode = 0
	return res, nil
}

// plumbCapture sets up pipes to capture stdout/stderr according to mode.
//
// Note on TTY-dependent commands (e.g., `git shortlog -sn`) and why we do not
// attach stdin.
//
// SYMPTOM
// - Running `git shortlog -sn` under this runner produced no output.
//
// WHY
// Using `git shortlog` as an example, this command can operate as a filter: when no revision/range
// is given, it may consume commits from stdin. In a non-interactive runner, stdin is not a TTY and
// is effectively closed (/dev/null), so there is nothing to read and the tool emits nothing.
//
// This is expected for commands that key behavior off isatty(0) or the presence of input on stdin.
//
// INTENTION
// We do NOT wire the child’s stdin to the parent terminal and we do NOT allocate a PTY. Reasons:
//   - inheriting a terminal re-enables interactive code paths (prompts, REPLs, wizards) and
//     turns quick "no input" exits into indefinite reads.
//   - interactive credentials and pagers can appear.
//   - PTY plumbing is platform-specific and may change output semantics.
//
// CONSEQUENCE
// Commands that implicitly require a TTY or stdin data will sometimes yield empty output or block
// if given a real TTY. There is no universal fix we can apply at the runner layer without
// sacrificing determinism or safety.
func plumbCapture(cmd *exec.Cmd, mode Mode, max int) (closeW func(), finalize func(*Result), _ error) {
	switch mode {
	case Combine:
		// One pipe shared by stdout/stderr: best ordering fidelity
		pr, pw, err := os.Pipe()
		if err != nil {
			return nil, nil, err
		}
		cmd.Stdout = pw
		cmd.Stderr = pw

		var capCombined capState
		done := make(chan struct{})
		go func() {
			defer close(done)
			copyWithLimit(&capCombined, pr, max)
			_ = pr.Close()
		}()

		closeW = func() { _ = pw.Close() }
		finalize = func(res *Result) {
			<-done
			res.Combined = capCombined.buf.String()
			if capCombined.truncated {
				res.Combined += ErrPrefixTruncated
			}
		}
		return closeW, finalize, nil

	case Split:
		stdoutR, stdoutW, err := os.Pipe()
		if err != nil {
			return nil, nil, err
		}
		stderrR, stderrW, err := os.Pipe()
		if err != nil {
			_ = stdoutR.Close()
			_ = stdoutW.Close()
			return nil, nil, err
		}
		cmd.Stdout = stdoutW
		cmd.Stderr = stderrW

		var capOut, capErr capState
		doneOut := make(chan struct{})
		doneErr := make(chan struct{})

		go func() {
			defer close(doneOut)
			copyWithLimit(&capOut, stdoutR, max)
			_ = stdoutR.Close()
		}()
		go func() {
			defer close(doneErr)
			copyWithLimit(&capErr, stderrR, max)
			_ = stderrR.Close()
		}()

		closeW = func() {
			_ = stdoutW.Close()
			_ = stderrW.Close()
		}
		finalize = func(res *Result) {
			<-doneOut
			<-doneErr
			res.Stdout = capOut.buf.String()
			res.Stderr = capErr.buf.String()
			if capOut.truncated {
				res.Stdout += ErrPrefixTruncated
			}
			if capErr.truncated {
				res.Stderr += ErrPrefixTruncated
			}
		}
		return closeW, finalize, nil
	}

	return nil, nil, fmt.Errorf("unhandled mode %d", mode)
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
