// Package ui implements the interactive terminal picker used when switching
// accounts without naming one.
//
// HuhPicker wraps charmbracelet/huh's select form; Picker is the seam the CLI
// depends on so tests can substitute a deterministic picker. Cancellation
// (Ctrl-C/Esc) is normalized to ErrCancelled.
package ui

import (
	"errors"
	"io"
	"os"
	"strconv"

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

// Picker asks the user to choose one option. Implementations must return
// ErrCancelled when the user aborts and must not return an empty value with a
// nil error when options are non-empty.
type Picker interface {
	// Pick shows title and options and returns the chosen option's Value.
	Pick(title string, options []Option) (string, error)
}

// HuhPicker is an interactive terminal picker backed by huh.
//
// Fields:
//   - Accessible: force huh's accessible (non-ANSI) select mode; it is also
//     enabled when AGY_SWITCH_ACCESSIBLE parses as true.
//   - In/Out: optional streams overriding the terminal. Nil uses huh's defaults
//     (os.Stdin/os.Stdout); tests inject strings.Reader/bytes.Buffer here.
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
// returning the chosen Value. It translates huh.ErrUserAborted into
// ErrCancelled so callers can exit quietly; other form/TTY errors propagate.
// Options are presented in order.
func (p HuhPicker) Pick(title string, options []Option) (string, error) {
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
	if p.accessible() {
		form.WithAccessible(true)
	}
	if p.In != nil {
		form.WithInput(p.In)
	}
	if p.Out != nil {
		form.WithOutput(p.Out)
	}
	if err := form.Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return "", ErrCancelled
		}
		return "", err
	}
	return selected, nil
}
