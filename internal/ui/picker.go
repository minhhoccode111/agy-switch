// Package ui implements interactive terminal prompts.
package ui

import (
	"errors"
	"io"
	"os"
	"strconv"

	"github.com/charmbracelet/huh"
)

// ErrCancelled is returned when the user aborts a prompt.
var ErrCancelled = errors.New("cancelled")

// Option is one choice in a picker.
type Option struct {
	Label string
	Value string
}

// Picker asks the user to choose one option.
type Picker interface {
	Pick(title string, options []Option) (string, error)
}

// HuhPicker is an interactive terminal picker backed by huh.
type HuhPicker struct {
	Accessible bool
	In         io.Reader
	Out        io.Writer
}

func (p HuhPicker) accessible() bool {
	if p.Accessible {
		return true
	}
	enabled, err := strconv.ParseBool(os.Getenv("AGY_SWITCH_ACCESSIBLE"))
	return err == nil && enabled
}

// Pick shows a select prompt and returns the chosen option's value.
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
