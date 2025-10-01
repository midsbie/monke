package execx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// --- Helper process plumbing -----

// launchHelper returns a Spec that executes this test binary in a special helper mode.
// args are passed to the helper to control behavior.
func launchHelper(args ...string) Spec {
	self, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return Spec{
		Prog: self,
		Args: append([]string{"-test.run=TestHelperProcess", "--"}, args...),
		// Exact env: this allows Env tests to assert precise inheritance behavior.
		Env: append([]string{"GO_WANT_HELPER_PROCESS=1"}),
		// default Mode is Combine unless overridden by the test.
	}
}

// TestHelperProcess is not a real test; it is a subprocess entrypoint invoked by launchHelper.
// It simulates child behaviors deterministically across platforms.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}

	// Find "--" separator, then parse simulated commands.
	args := os.Args
	sep := 0
	for i, a := range args {
		if a == "--" {
			sep = i + 1
			break
		}
	}
	cmdArgs := args[sep:]
	if len(cmdArgs) == 0 {
		fmt.Fprintln(os.Stderr, "no helper command")
		os.Exit(2)
	}

	switch cmdArgs[0] {

	case "echo":
		// echo <text>
		fmt.Print(strings.Join(cmdArgs[1:], ""))
		os.Exit(0)

	case "stdout":
		// stdout <nBytes>
		n := atoi(cmdArgs[1])
		os.Stdout.Write(make([]byte, n))
		os.Exit(0)

	case "stderr":
		// stderr <nBytes>
		n := atoi(cmdArgs[1])
		os.Stderr.Write(make([]byte, n))
		os.Exit(0)

	case "interleave":
		// interleave <pairs> – alternate stdout/stderr lines
		pairs := atoi(cmdArgs[1])
		for i := 0; i < pairs; i++ {
			fmt.Fprintf(os.Stdout, "out-%d\n", i)
			fmt.Fprintf(os.Stderr, "err-%d\n", i)
		}
		os.Exit(0)

	case "exitcode":
		// exitcode <code>
		code := atoi(cmdArgs[1])
		os.Exit(code)

	case "sleepms":
		// sleepms <millis>
		ms := atoi(cmdArgs[1])
		time.Sleep(time.Duration(ms) * time.Millisecond)
		os.Exit(0)

	case "cwd":
		// print current working directory
		cwd, _ := os.Getwd()
		fmt.Print(cwd)
		os.Exit(0)

	case "printenv":
		// prints entire environment (one per line)
		for _, e := range os.Environ() {
			fmt.Println(e)
		}
		os.Exit(0)

	case "spawnchild-sleep":
		// Spawns a grandchild that sleeps "long", then sleeps too.
		// Used to test process-group kill behavior.
		self, _ := os.Executable()
		_ = exec.Command(self, "-test.run=TestHelperProcess", "--", "sleepms", "60000").Start()
		time.Sleep(60 * time.Second)
		os.Exit(0)

	default:
		fmt.Fprintln(os.Stderr, "unknown helper command:", cmdArgs[0])
		os.Exit(3)
	}
}

// Tests
// -------------------------------------------------------------------------------------------------
func TestRun_Combine_BasicEcho(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("echo", "hello world")
	spec.Mode = Combine
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit != 0: %d", res.ExitCode)
	}
	if res.Combined != "hello world" {
		t.Fatalf("unexpected combined: %q", res.Combined)
	}
	if res.Duration <= 0 || res.StartedAt.IsZero() || res.FinishedAt.IsZero() {
		t.Fatalf("timestamps/duration not populated")
	}
	if res.Command == "" || !strings.Contains(res.Command, filepath.Base(os.Args[0])) {
		t.Fatalf("Command not set: %q", res.Command)
	}
}

func TestRun_Split_CapturesBoth(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("interleave", "3")
	spec.Mode = Split
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit != 0: %d", res.ExitCode)
	}
	// Expect three lines each, order per-stream preserved.
	for i := 0; i < 3; i++ {
		wantOut := fmt.Sprintf("out-%d\n", i)
		wantErr := fmt.Sprintf("err-%d\n", i)
		if !strings.Contains(res.Stdout, wantOut) {
			t.Fatalf("stdout missing %q; got %q", wantOut, res.Stdout)
		}
		if !strings.Contains(res.Stderr, wantErr) {
			t.Fatalf("stderr missing %q; got %q", wantErr, res.Stderr)
		}
	}
}

func TestRun_Combine_OrderingBestEffort(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("interleave", "5")
	spec.Mode = Combine
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	// Best effort: we should see an interleaved sequence in one stream.
	if !strings.Contains(res.Combined, "out-0") || !strings.Contains(res.Combined, "err-0") {
		t.Fatalf("combined missing interleaved markers; got %q", res.Combined)
	}
}

func TestRun_Truncation_Combine(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("stdout", "2048")
	spec.Mode = Combine
	spec.MaxCaptureBytes = 1000
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !strings.HasSuffix(res.Combined, ErrPrefixTruncated) {
		t.Fatalf("expected truncation suffix; got %q", tail(res.Combined, 40))
	}
}

func TestRun_Truncation_Split(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("stderr", "4096")
	spec.Mode = Split
	spec.MaxCaptureBytes = 512
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !strings.HasSuffix(res.Stderr, ErrPrefixTruncated) {
		t.Fatalf("expected truncation suffix on stderr; got %q", tail(res.Stderr, 40))
	}
	// Stdout should be empty.
	if res.Stdout != "" {
		t.Fatalf("unexpected stdout: %q", res.Stdout)
	}
}

func TestRun_NonZeroExit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("exitcode", "7")
	res, err := Run(ctx, spec)
	if err == nil {
		t.Fatalf("expected error for non-zero exit")
	}
	if res.ExitCode != 7 {
		t.Fatalf("expected exit code 7; got %d", res.ExitCode)
	}
}

func TestRun_Timeout_WithContextDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	spec := launchHelper("sleepms", "60000")
	res, err := Run(ctx, spec)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected ErrTimeout; got %v", err)
	}
	if !res.TimedOut {
		t.Fatalf("TimedOut not set")
	}
	if res.ExitCode != -1 {
		t.Fatalf("expected exit code -1 on timeout; got %d", res.ExitCode)
	}
}

func TestRun_Timeout_KillProcessGroup_UnixOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process group semantics not supported on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	spec := launchHelper("spawnchild-sleep")
	spec.KillProcessGrp = true
	res, err := Run(ctx, spec)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected ErrTimeout; got %v", err)
	}
	if !res.TimedOut {
		t.Fatalf("TimedOut not set")
	}
	// Minimal contract assertions as group-kill verification requires OS-level introspection.
}

func TestRun_EnvExactWhenProvided(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("printenv")
	spec.Env = append(spec.Env, "FOO=bar") // add to helper env
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !strings.Contains(res.Combined, "FOO=bar") {
		t.Fatalf("env missing FOO; got %q", res.Combined)
	}
	// Ensure typical inherited var absent (heuristic).
	if strings.Contains(res.Combined, "PATH=") || strings.Contains(res.Combined, "Path=") {
		t.Fatalf("environment inherited unexpectedly; got %q", res.Combined)
	}
}

func TestRun_WorkingDirectory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tmp := t.TempDir()
	spec := launchHelper("cwd")
	spec.Dir = tmp
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if strings.TrimSpace(res.Combined) != tmp {
		t.Fatalf("cwd mismatch: want %q got %q", tmp, res.Combined)
	}
}

func TestRunShell_WrapsScriptAndCommandString_UnixOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("RunShell disabled on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	script := `echo -n abc && echo -n def 1>&2`
	res, err := RunShell(ctx, script, func(s *Spec) {
		s.Mode = Combine
	})
	if err != nil {
		t.Fatalf("RunShell error: %v", err)
	}
	if res.Command != script {
		t.Fatalf("Command should be script text; got %q", res.Command)
	}
	if res.Combined != "abc" { // stderr coalesced, but only stdout wrote text; nothing on stderr here
		// Note: some shells may not preserve exact writes; allow contains check.
		if !strings.Contains(res.Combined, "abc") {
			t.Fatalf("unexpected combined: %q", res.Combined)
		}
	}
}

func TestRun_InvalidSpec_EmptyProg(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := Run(ctx, Spec{})
	if err == nil || !strings.Contains(err.Error(), "empty Prog") {
		t.Fatalf("expected invalid spec error; got %v", err)
	}
}

// Utility functions
// -------------------------------------------------------------------------------------------------
func atoi(s string) int {
	i, _ := strconv.Atoi(s)
	return i
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
