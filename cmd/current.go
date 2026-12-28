package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// newCurrentCmd builds `current`, which prints the active agy account's email,
// tier, and saved profile name. Missing email or tier renders as "-" and a live
// login with no matching saved profile renders as "(unsaved)". Current errors
// (for example ErrNotSignedIn) propagate before any output is written.
func newCurrentCmd(svc Service, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: "Show the active agy account",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			cur, err := svc.Current()
			if err != nil {
				return err
			}
			email := cur.Email
			if email == "" {
				email = "-"
			}
			tier := cur.Tier
			if tier == "" {
				tier = "-"
			}
			profile := cur.ProfileName
			if profile == "" {
				profile = "(unsaved)"
			}
			fmt.Fprintf(out, "Email:    %s\nTier:     %s\nSaved as: %s\n", email, tier, profile)
			return nil
		},
	}
}
