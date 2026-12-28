// Package ui implements the interactive terminal picker used when switching
// accounts without naming one.
//
// HuhPicker wraps charmbracelet/huh's select form (with a context-aware line
// prompt for accessible mode); Picker is the seam the CLI depends on so tests
// can substitute a deterministic picker. User cancellation (Ctrl-C/Esc/EOF) is
// normalized to ErrCancelled, while context cancellation returns ctx.Err().
package ui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
)

// ErrCancelled is returned when the user aborts a prompt. Callers treat it as
// a quiet no-op rather than an error.
var ErrCancelled = errors.New("cancelled")

// Option is one choice in a picker.
//
// Fields:
//   - Label: text shown to the user.
//   - Value: stable value returned by Picker.Pick; the CLI passes profile
//     names here.
type Option struct {
	Label string
	Value string
}

// Picker asks the user to choose one option. Implementations must honor ctx
// cancellation, return ErrCancelled when the user aborts, and must not return
// an empty value with a nil error when options are non-empty.
type Picker interface {
	// Pick shows title and options and returns the chosen option's Value.
	Pick(ctx context.Context, title string, options []Option) (string, error)
}

// HuhPicker is an interactive terminal picker backed by huh.
//
// Fields:
//   - Accessible: force accessible (non-ANSI) line-prompt mode; it is also
//     enabled when AGY_SWITCH_ACCESSIBLE parses as true.
//   - In/Out: optional streams overriding the terminal. Nil uses os.Stdin and
//     os.Stdout; tests inject strings.Reader/io.Pipe/bytes.Buffer here.
type HuhPicker struct {
	Accessible bool
	In         io.Reader
	Out        io.Writer
}

// accessible reports whether accessible mode should be used: the Accessible
// field wins, otherwise AGY_SWITCH_ACCESSIBLE is parsed with strconv.ParseBool
// (unset, invalid, or false values leave normal mode on).
func (p HuhPicker) accessible() bool {
	if p.Accessible {
		return true
	}
	enabled, err := strconv.ParseBool(os.Getenv("AGY_SWITCH_ACCESSIBLE"))
	return err == nil && enabled
}

// Pick shows a select prompt titled title, listing options by Label and
// returning the chosen Value. It rejects empty options, checks ctx before
// prompting, translates huh.ErrUserAborted (and EOF in accessible mode) into
// ErrCancelled, and returns ctx.Err() when ctx cancels the prompt.
func (p HuhPicker) Pick(ctx context.Context, title string, options []Option) (string, error) {
	if len(options) == 0 {
		return "", errors.New("no options to choose from")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if p.accessible() {
		return pickAccessible(ctx, title, options, p.In, p.Out)
	}

	var selected string
	choices := make([]huh.Option[string], 0, len(options))
	for _, o := range options {
		choices = append(choices, huh.NewOption(o.Label, o.Value))
	}
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title(title).
				Options(choices...).
				Value(&selected),
		),
	)
	if p.In != nil {
		form.WithInput(p.In)
	}
	if p.Out != nil {
		form.WithOutput(p.Out)
	}
	if err := form.RunWithContext(ctx); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, huh.ErrUserAborted) {
			return "", ErrCancelled
		}
		return "", err
	}
	return selected, nil
}

type lineResult struct {
	line string
	err  error
}

// pickAccessible runs a plain numbered-line prompt that honors ctx cancellation
// and treats EOF as ErrCancelled. All writes to out happen on the caller's
// goroutine so callers passing a bytes.Buffer remain race-free.
//
// Limitation: because bufio.Reader.ReadString cannot be interrupted without
// closing in, canceling ctx returns ctx.Err() immediately while the reader
// goroutine remains blocked until in yields a line, closes, or the process
// exits (the closed req channel ensures it exits right after that read).
func pickAccessible(ctx context.Context, title string, options []Option, in io.Reader, out io.Writer) (string, error) {
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}

	fmt.Fprintln(out, title)
	for i, o := range options {
		fmt.Fprintf(out, "%d. %s\n", i+1, o.Label)
	}

	req := make(chan struct{})
	res := make(chan lineResult, 1)
	defer close(req)

	go func() {
		br := bufio.NewReader(in)
		for range req {
			line, err := br.ReadString('\n')
			res <- lineResult{line: line, err: err}
			if err != nil {
				return
			}
		}
	}()

	prompt := fmt.Sprintf("Enter a number between 1 and %d: ", len(options))
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fmt.Fprint(out, prompt)
		select {
		case req <- struct{}{}:
		case <-ctx.Done():
			return "", ctx.Err()
		}

		var r lineResult
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case r = <-res:
		}

		trimmed := strings.TrimSpace(r.line)
		if n, err := strconv.Atoi(trimmed); err == nil && n >= 1 && n <= len(options) {
			return options[n-1].Value, nil
		}
		if r.err != nil {
			if errors.Is(r.err, io.EOF) {
				return "", ErrCancelled
			}
			return "", r.err
		}
		fmt.Fprintf(out, "Invalid: must be a number between 1 and %d\n", len(options))
	}
}
