package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

func newRemoveCmd(svc Service, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:     "remove <name>",
		Short:   "Remove a saved account",
		Aliases: []string{"rm"},
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := svc.Remove(args[0]); err != nil {
				return err
			}
			fmt.Fprintf(out, "Removed %s\n", args[0])
			return nil
		},
	}
}
