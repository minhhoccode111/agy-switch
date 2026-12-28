package cmd

import (
	"fmt"
	"io"

	"github.com/minhhoccode111/agy-switch/internal/ui"
	"github.com/spf13/cobra"
)

func newUseCmd(svc Service, picker ui.Picker, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "use [name]",
		Short: "Switch to a saved account (pick interactively if no name is given)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return runInteractiveUse(svc, picker, out)
			}
			p, err := svc.Use(args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Switched to %s\n", formatProfile(p))
			return nil
		},
	}
}
