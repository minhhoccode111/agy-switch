package agy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// agy CLI execution — overview.
//
// ExecRunner is the only place that starts the external agy binary. It maps
// Runner's three operations to agy subcommands:
//
//	Login   agy login [--no-browser]
//	Logout  agy logout
//	Usage   agy --no-server usage --json
//
// Interactive commands (login/logout) inherit the terminal streams configured
// on ExecRunner; Usage captures stdout/stderr and enforces a per-call deadline
// (Timeout, defaulting to 2 minutes via NewExecRunner) so a stalled network
// call cannot wedge Manager.Usage's swap-and-restore loop. All commands run via
// exec.CommandContext: cancellation kills the child and is surfaced as
// context.Canceled or context.DeadlineExceeded instead of the generic killed
// signal error.

// defaultUsageTimeout bounds one `agy usage --json` invocation when the
// ExecRunner was built by NewExecRunner. It leaves room for a network token
// refresh while preventing a hung child from holding the active keyring slot.
const defaultUsageTimeout = 2 * time.Minute

// interactiveShutdownDelay is how long Login and Logout wait for agy to exit
// cleanly after receiving SIGINT before os/exec kills the process.
const interactiveShutdownDelay = 3 * time.Second

// configureInterrupt arranges for ctx cancellation to send os.Interrupt to
// interactive agy subprocesses (falling back to Kill on signal errors) and
// bounds how long Wait delays before closing pipes and returning.
func configureInterrupt(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(os.Interrupt); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = interactiveShutdownDelay
}

// Runner executes the agy CLI operations needed for account management.
// Implementations must honor ctx cancellation; Manager.Usage relies on it to
// stop swapping credentials and restore the original login.
type Runner interface {
	// Login runs agy's interactive login flow. noBrowser adds --no-browser for
	// the code-paste flow instead of opening a browser.
	Login(ctx context.Context, noBrowser bool) error
	// Logout runs agy's logout flow, clearing its active login.
	Logout(ctx context.Context) error
	// Usage returns the parsed quota report for the currently active keyring
	// credential. It must not prompt interactively.
	Usage(ctx context.Context) (Usage, error)
}

// ExecRunner runs the real agy binary through os/exec.
//
// Fields:
//   - Binary: executable name or path; empty defaults to "agy".
//   - Stdin/Stdout/Stderr: streams for Login/Logout. NewExecRunner wires them
//     to the current process's terminal; Usage buffers its own output.
//   - Timeout: per-call limit for Usage; zero or negative disables the extra
//     timeout and leaves only the caller's context deadline.
type ExecRunner struct {
	Binary  string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Timeout time.Duration
}

// NewExecRunner returns a runner wired to the current process's terminal, with
// Binary set to "agy" and the default two-minute Usage timeout.
func NewExecRunner() *ExecRunner {
	return &ExecRunner{
		Binary:  "agy",
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Timeout: defaultUsageTimeout,
	}
}

// binary returns r.Binary, or "agy" when it is empty.
func (r ExecRunner) binary() string {
	if r.Binary == "" {
		return "agy"
	}
	return r.Binary
}

// Login runs `agy login`, adding `--no-browser` when requested, with the
// runner's terminal streams attached so the interactive browser or code-paste
// flow works.
//
// Cancellation sends SIGINT via ctx (falling back to Kill after
// interactiveShutdownDelay); if ctx is done the returned error wraps ctx.Err(),
// otherwise it wraps the exec failure with an "agy login" prefix.
func (r ExecRunner) Login(ctx context.Context, noBrowser bool) error {
	args := []string{"login"}
	if noBrowser {
		args = append(args, "--no-browser")
	}
	cmd := exec.CommandContext(ctx, r.binary(), args...)
	configureInterrupt(cmd)
	cmd.Stdin = r.Stdin
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("agy login: %w", ctx.Err())
		}
		return fmt.Errorf("agy login: %w", err)
	}
	return nil
}

// Logout runs `agy logout` with the runner's terminal streams attached.
//
// Cancellation sends SIGINT via ctx (falling back to Kill after
// interactiveShutdownDelay); if ctx is done the returned error wraps ctx.Err(),
// otherwise it wraps the exec failure with an "agy logout" prefix.
func (r ExecRunner) Logout(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, r.binary(), "logout")
	configureInterrupt(cmd)
	cmd.Stdin = r.Stdin
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("agy logout: %w", ctx.Err())
		}
		return fmt.Errorf("agy logout: %w", err)
	}
	return nil
}

// Usage runs `agy --no-server usage --json` with stdout/stderr captured and
// parses the result with ParseUsage.
//
// If r.Timeout > 0 the call derives a deadline context from ctx. On failure the
// returned error wraps ctx.Err() when the context expired or was canceled,
// otherwise the exec error; trimmed stderr (falling back to stdout) is appended
// as detail when present. Cancellation kills the child so Manager.Usage can
// restore the active keyring slot promptly.
func (r ExecRunner) Usage(ctx context.Context) (Usage, error) {
	if r.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, r.binary(), "--no-server", "usage", "--json")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		wrapped := err
		if ctx.Err() != nil {
			wrapped = ctx.Err()
		}
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		if detail != "" {
			return Usage{}, fmt.Errorf("agy usage: %w: %s", wrapped, detail)
		}
		return Usage{}, fmt.Errorf("agy usage: %w", wrapped)
	}
	return ParseUsage(stdout.Bytes())
}
