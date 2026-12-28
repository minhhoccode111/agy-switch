package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// newRemoveCmd builds `remove <name>` (alias `rm`), which deletes only the saved
// profile and prints confirmation. The live agy session is untouched; unknown
// names return app.ErrProfileNotFound from Service.Remove.
func newRemoveCmd(svc Service, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:     "remove <name>",
		Short:   "Remove a saved account",
		Aliases: []string{"rm"},
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := svc.Remove(args[0]); err != nil {
				return err
			}
			fmt.Fprintf(out, "Removed %s\n", args[0])
			return nil
		},
	}
}
