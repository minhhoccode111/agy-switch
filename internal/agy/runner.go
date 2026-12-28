package agy

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Runner executes agy commands.
type Runner interface {
	Login(noBrowser bool) error
	Logout() error
	Usage() (Usage, error)
}

// ExecRunner runs the real agy binary.
type ExecRunner struct {
	Binary string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// NewExecRunner returns a runner wired to the current process's terminal.
func NewExecRunner() *ExecRunner {
	return &ExecRunner{
		Binary: "agy",
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
}

func (r ExecRunner) binary() string {
	if r.Binary == "" {
		return "agy"
	}
	return r.Binary
}

func (r ExecRunner) Login(noBrowser bool) error {
	args := []string{"login"}
	if noBrowser {
		args = append(args, "--no-browser")
	}
	cmd := exec.Command(r.binary(), args...)
	cmd.Stdin = r.Stdin
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("agy login: %w", err)
	}
	return nil
}

func (r ExecRunner) Logout() error {
	cmd := exec.Command(r.binary(), "logout")
	cmd.Stdin = r.Stdin
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("agy logout: %w", err)
	}
	return nil
}

func (r ExecRunner) Usage() (Usage, error) {
	cmd := exec.Command(r.binary(), "--no-server", "usage", "--json")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		if detail != "" {
			return Usage{}, fmt.Errorf("agy usage: %w: %s", err, detail)
		}
		return Usage{}, fmt.Errorf("agy usage: %w", err)
	}
	return ParseUsage(stdout.Bytes())
}
