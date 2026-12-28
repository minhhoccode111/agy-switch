package agy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFakeAgy(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "agy")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExecRunnerUsageRunsNoServerAndParsesOutput(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	jsonFile := filepath.Join(t.TempDir(), "usage.json")
	if err := os.WriteFile(jsonFile, []byte(sampleUsageJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := writeFakeAgy(t, `printf '%s\n' "$@" > "$ARGS_FILE"
cat "$JSON_FILE"
`)
	t.Setenv("ARGS_FILE", argsFile)
	t.Setenv("JSON_FILE", jsonFile)

	usage, err := ExecRunner{Binary: bin}.Usage(context.Background())
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if len(usage.Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(usage.Groups))
	}
	args, _ := os.ReadFile(argsFile)
	got := strings.Fields(string(args))
	want := []string{"--no-server", "usage", "--json"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("args = %v, want %v", got, want)
	}
}

func TestExecRunnerUsageIncludesStderrOnFailure(t *testing.T) {
	bin := writeFakeAgy(t, `echo "boom" >&2
exit 3
`)
	_, err := ExecRunner{Binary: bin}.Usage(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error = %v, want stderr included", err)
	}
}

func TestExecRunnerUsageHonorsContextCancellation(t *testing.T) {
	bin := writeFakeAgy(t, "exec sleep 5\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(100*time.Millisecond, cancel)

	start := time.Now()
	_, err := (ExecRunner{Binary: bin}).Usage(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("Usage took %v after cancellation", elapsed)
	}
}

func TestExecRunnerUsageTimesOut(t *testing.T) {
	bin := writeFakeAgy(t, "exec sleep 5\n")

	start := time.Now()
	_, err := (ExecRunner{Binary: bin, Timeout: 100 * time.Millisecond}).Usage(context.Background())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("Usage took %v after timeout", elapsed)
	}
}

func TestNewExecRunnerSetsUsageTimeout(t *testing.T) {
	if NewExecRunner().Timeout <= 0 {
		t.Fatal("default usage timeout must be positive")
	}
}

func TestExecRunnerLoginArgs(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	bin := writeFakeAgy(t, `printf '%s\n' "$@" > "$ARGS_FILE"
`)
	t.Setenv("ARGS_FILE", argsFile)

	if err := (ExecRunner{Binary: bin}).Login(context.Background(), false); err != nil {
		t.Fatalf("Login(false): %v", err)
	}
	args, _ := os.ReadFile(argsFile)
	if got := strings.TrimSpace(string(args)); got != "login" {
		t.Fatalf("args = %q, want %q", got, "login")
	}

	if err := (ExecRunner{Binary: bin}).Login(context.Background(), true); err != nil {
		t.Fatalf("Login(true): %v", err)
	}
	args, _ = os.ReadFile(argsFile)
	if got := strings.TrimSpace(string(args)); got != "login\n--no-browser" {
		t.Fatalf("args = %q, want %q", got, "login\n--no-browser")
	}
}

func TestExecRunnerLogoutArgs(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	bin := writeFakeAgy(t, `printf '%s\n' "$@" > "$ARGS_FILE"
`)
	t.Setenv("ARGS_FILE", argsFile)

	if err := (ExecRunner{Binary: bin}).Logout(context.Background()); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	args, _ := os.ReadFile(argsFile)
	if got := strings.TrimSpace(string(args)); got != "logout" {
		t.Fatalf("args = %q, want %q", got, "logout")
	}
}

func waitForFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

func TestExecRunnerLoginSendsInterruptOnCancel(t *testing.T) {
	dir := t.TempDir()
	readyFile := filepath.Join(dir, "ready")
	sigFile := filepath.Join(dir, "sig")
	bin := writeFakeAgy(t, `trap 'echo int > "$SIG_FILE"; exit 130' INT
: > "$READY_FILE"
sleep 5 &
wait $!
`)
	t.Setenv("READY_FILE", readyFile)
	t.Setenv("SIG_FILE", sigFile)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- (ExecRunner{Binary: bin}).Login(ctx, false)
	}()

	waitForFile(t, readyFile, 2*time.Second)
	cancel()

	if err := <-errCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("Login error = %v, want context.Canceled", err)
	}
	got, err := os.ReadFile(sigFile)
	if err != nil {
		t.Fatalf("ReadFile(sigFile): %v", err)
	}
	if strings.TrimSpace(string(got)) != "int" {
		t.Fatalf("sigFile = %q, want %q", string(got), "int")
	}
}

func TestExecRunnerLogoutSendsInterruptOnCancel(t *testing.T) {
	dir := t.TempDir()
	readyFile := filepath.Join(dir, "ready")
	sigFile := filepath.Join(dir, "sig")
	bin := writeFakeAgy(t, `trap 'echo int > "$SIG_FILE"; exit 130' INT
: > "$READY_FILE"
sleep 5 &
wait $!
`)
	t.Setenv("READY_FILE", readyFile)
	t.Setenv("SIG_FILE", sigFile)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- (ExecRunner{Binary: bin}).Logout(ctx)
	}()

	waitForFile(t, readyFile, 2*time.Second)
	cancel()

	if err := <-errCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("Logout error = %v, want context.Canceled", err)
	}
	got, err := os.ReadFile(sigFile)
	if err != nil {
		t.Fatalf("ReadFile(sigFile): %v", err)
	}
	if strings.TrimSpace(string(got)) != "int" {
		t.Fatalf("sigFile = %q, want %q", string(got), "int")
	}
}
