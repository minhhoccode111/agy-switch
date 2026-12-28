package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// newLoginCmd builds `login <name>`, which delegates to Service.Login with the
// command context (so cancellation can kill agy and trigger rollback) and prints
// the saved profile summary. --no-browser selects agy's code-paste flow; --force
// allows replacing an existing saved name.
func newLoginCmd(svc Service, out io.Writer) *cobra.Command {
	var noBrowser, force bool
	cmd := &cobra.Command{
		Use:   "login <name>",
		Short: "Sign in to an account through agy and save it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := svc.Login(cmd.Context(), args[0], noBrowser, force)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Logged in as %s\n", formatProfile(p))
			return nil
		},
	}
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "print the sign-in URL instead of opening a browser")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing saved account")
	return cmd
}
