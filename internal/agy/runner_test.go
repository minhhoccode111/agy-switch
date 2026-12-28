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
