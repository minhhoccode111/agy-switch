package agy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const defaultUsageTimeout = 2 * time.Minute

// Runner executes agy commands.
type Runner interface {
	Login(ctx context.Context, noBrowser bool) error
	Logout(ctx context.Context) error
	Usage(ctx context.Context) (Usage, error)
}

// ExecRunner runs the real agy binary.
type ExecRunner struct {
	Binary  string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Timeout time.Duration
}

// NewExecRunner returns a runner wired to the current process's terminal.
func NewExecRunner() *ExecRunner {
	return &ExecRunner{
		Binary:  "agy",
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Timeout: defaultUsageTimeout,
	}
}

func (r ExecRunner) binary() string {
	if r.Binary == "" {
		return "agy"
	}
	return r.Binary
}

func (r ExecRunner) Login(ctx context.Context, noBrowser bool) error {
	args := []string{"login"}
	if noBrowser {
		args = append(args, "--no-browser")
	}
	cmd := exec.CommandContext(ctx, r.binary(), args...)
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

func (r ExecRunner) Logout(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, r.binary(), "logout")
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
