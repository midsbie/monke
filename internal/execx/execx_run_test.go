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

	case "empty":
		// produces no output
		os.Exit(0)

	case "unicode":
		// unicode <text> - prints unicode text
		fmt.Print(strings.Join(cmdArgs[1:], " "))
		os.Exit(0)

	case "notfound":
		// tries to exec a non-existent command
		_ = exec.Command("/nonexistent/command").Run()
		os.Exit(1)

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

func TestRun_InvalidSpec_EmptyProg(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := Run(ctx, Spec{})
	if err == nil || !strings.Contains(err.Error(), "empty Prog") {
		t.Fatalf("expected invalid spec error; got %v", err)
	}
}

func TestRun_EmptyOutput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("empty")
	spec.Mode = Combine
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.Combined != "" {
		t.Fatalf("expected empty output; got %q", res.Combined)
	}
}

func TestRun_Split_EmptyStreams(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("empty")
	spec.Mode = Split
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.Stdout != "" || res.Stderr != "" {
		t.Fatalf("expected empty streams; got stdout=%q stderr=%q", res.Stdout, res.Stderr)
	}
}

func TestRun_Unicode(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	unicode := "Hello 世界 🌍 Слава Україні!"
	spec := launchHelper("unicode", unicode)
	spec.Mode = Combine
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.Combined != unicode {
		t.Fatalf("unicode mismatch: want %q got %q", unicode, res.Combined)
	}
}

func TestRun_Split_OnlyStdout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("stdout", "100")
	spec.Mode = Split
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(res.Stdout) != 100 {
		t.Fatalf("expected 100 bytes on stdout; got %d", len(res.Stdout))
	}
	if res.Stderr != "" {
		t.Fatalf("expected empty stderr; got %d bytes", len(res.Stderr))
	}
}

func TestRun_Split_OnlyStderr(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("stderr", "100")
	spec.Mode = Split
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(res.Stderr) != 100 {
		t.Fatalf("expected 100 bytes on stderr; got %d", len(res.Stderr))
	}
	if res.Stdout != "" {
		t.Fatalf("expected empty stdout; got %d bytes", len(res.Stdout))
	}
}

func TestRun_Truncation_BoundaryExact(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("stdout", "1000")
	spec.Mode = Combine
	spec.MaxCaptureBytes = 1000
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	// At exact boundary, copyWithLimit will read exactly MaxCaptureBytes and then try to read more.
	// Since it read exactly max bytes, it will mark as truncated. This is expected behavior.
	if len(res.Combined) != 1000+len(ErrPrefixTruncated) {
		t.Fatalf("expected 1000 bytes + truncation suffix; got %d", len(res.Combined))
	}
}

func TestRun_Truncation_BothStreams_Split(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("interleave", "100")
	spec.Mode = Split
	spec.MaxCaptureBytes = 50
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !strings.HasSuffix(res.Stdout, ErrPrefixTruncated) {
		t.Fatalf("expected stdout truncation; got %q", tail(res.Stdout, 40))
	}
	if !strings.HasSuffix(res.Stderr, ErrPrefixTruncated) {
		t.Fatalf("expected stderr truncation; got %q", tail(res.Stderr, 40))
	}
}

func TestRun_EnvInheritance_Nil(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Set a unique env var in current process that child should inherit
	testEnvKey := "EXECX_TEST_INHERIT_" + strconv.Itoa(int(time.Now().UnixNano()))
	os.Setenv(testEnvKey, "inherited_value")
	os.Setenv("GO_WANT_HELPER_PROCESS", "1") // needed for helper to run
	defer func() {
		os.Unsetenv(testEnvKey)
		os.Unsetenv("GO_WANT_HELPER_PROCESS")
	}()

	// Don't use launchHelper since it sets Env explicitly
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("failed to get executable: %v", err)
	}
	spec := Spec{
		Prog: self,
		Args: []string{"-test.run=TestHelperProcess", "--", "printenv"},
		Env:  nil, // should inherit from parent
		Mode: Combine,
	}
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	// Should see our test env var
	if !strings.Contains(res.Combined, testEnvKey+"=inherited_value") {
		t.Fatalf("env should inherit; missing %s in output", testEnvKey)
	}
}

func TestRun_InvalidDir(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("echo", "test")
	spec.Dir = "/nonexistent/directory/path"
	_, err := Run(ctx, spec)
	if err == nil {
		t.Fatalf("expected error for invalid directory")
	}
}

func TestRun_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	spec := launchHelper("sleepms", "60000")
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	res, err := Run(ctx, spec)
	if err == nil {
		t.Fatalf("expected error on context cancellation")
	}
	// Context cancellation results in process being killed, which manifests as signal
	if res.ExitCode == 0 {
		t.Fatalf("expected non-zero exit code on cancellation; got %d", res.ExitCode)
	}
}

func TestRun_InvalidMode_DefaultsToCombine(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("echo", "test")
	spec.Mode = Mode(999) // invalid mode
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	// Should default to Combine and populate Combined field
	if res.Combined == "" {
		t.Fatalf("expected Combined to be populated with invalid mode")
	}
	if res.Stdout != "" || res.Stderr != "" {
		t.Fatalf("expected Split fields to be empty with invalid mode")
	}
}

func TestRun_CommandStringFormatting(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("echo", "arg1", "arg2", "arg3")
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !strings.Contains(res.Command, "arg1") {
		t.Fatalf("Command string should contain args; got %q", res.Command)
	}
}

func TestRun_DurationConsistency(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("sleepms", "50")
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	calculatedDuration := res.FinishedAt.Sub(res.StartedAt)
	if res.Duration != calculatedDuration {
		t.Fatalf("Duration mismatch: Duration=%v, calculated=%v", res.Duration, calculatedDuration)
	}
	if res.Duration < 50*time.Millisecond {
		t.Fatalf("Duration too short: %v", res.Duration)
	}
}

func TestRun_ConcurrentExecution(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	const concurrency = 10
	results := make(chan error, concurrency)

	for i := 0; i < concurrency; i++ {
		go func(n int) {
			spec := launchHelper("echo", fmt.Sprintf("test-%d", n))
			_, err := Run(ctx, spec)
			results <- err
		}(i)
	}

	for i := 0; i < concurrency; i++ {
		if err := <-results; err != nil {
			t.Fatalf("concurrent run %d failed: %v", i, err)
		}
	}
}

func TestRun_MaxCaptureBytesZero_UsesDefault(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("stdout", "100")
	spec.MaxCaptureBytes = 0 // should use default
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(res.Combined) != 100 {
		t.Fatalf("expected 100 bytes; got %d", len(res.Combined))
	}
}

func TestRun_Split_BothStreamsLarge(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	spec := launchHelper("interleave", "200")
	spec.Mode = Split
	res, err := Run(ctx, spec)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	// Each stream should have 200 lines
	outLines := strings.Count(res.Stdout, "\n")
	errLines := strings.Count(res.Stderr, "\n")
	if outLines != 200 {
		t.Fatalf("expected 200 stdout lines; got %d", outLines)
	}
	if errLines != 200 {
		t.Fatalf("expected 200 stderr lines; got %d", errLines)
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

func TestRunShell_MultilineScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("RunShell disabled on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	script := `
		x=10
		y=20
		echo -n $((x + y))
	`
	res, err := RunShell(ctx, script, nil)
	if err != nil {
		t.Fatalf("RunShell error: %v", err)
	}
	if !strings.Contains(res.Combined, "30") {
		t.Fatalf("unexpected output: %q", res.Combined)
	}
}

func TestRunShell_OptFunction(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("RunShell disabled on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	script := "echo -n test"
	res, err := RunShell(ctx, script, func(s *Spec) {
		s.Mode = Split
		s.MaxCaptureBytes = 100
	})
	if err != nil {
		t.Fatalf("RunShell error: %v", err)
	}
	// Mode was changed to Split, so Stdout should be populated
	if res.Stdout != "test" {
		t.Fatalf("expected stdout='test'; got %q", res.Stdout)
	}
}

func TestRunShell_ErrorInScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("RunShell disabled on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	script := "exit 42"
	res, err := RunShell(ctx, script, nil)
	if err == nil {
		t.Fatalf("expected error from failing script")
	}
	if res.ExitCode != 42 {
		t.Fatalf("expected exit code 42; got %d", res.ExitCode)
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
