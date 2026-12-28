package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// newSaveCmd builds `save <name>`, which snapshots the active agy login under
// name and prints the saved profile summary. --force allows overwriting an
// existing saved profile; without it Service.Save returns app.ErrProfileExists.
func newSaveCmd(svc Service, out io.Writer) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "save <name>",
		Short: "Save the currently signed-in account under a name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := svc.Save(cmd.Context(), args[0], force)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Saved %s\n", formatProfile(p))
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing saved account")
	return cmd
}
