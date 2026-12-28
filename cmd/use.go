package cmd

import (
	"fmt"
	"io"

	"github.com/minhhoccode111/agy-switch/internal/ui"
	"github.com/spf13/cobra"
)

// newUseCmd builds `use [name]`. With no argument it delegates to
// runInteractiveUse; with a name it switches directly through Service.Use,
// prints the switched profile summary, and lets errors (for example
// app.ErrProfileNotFound) propagate.
func newUseCmd(svc Service, picker ui.Picker, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "use [name]",
		Short: "Switch to a saved account (pick interactively if no name is given)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return runInteractiveUse(cmd.Context(), svc, picker, out)
			}
			p, err := svc.Use(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Switched to %s\n", formatProfile(p))
			return nil
		},
	}
}
