package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

func newCurrentCmd(svc Service, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: "Show the active agy account",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cur, err := svc.Current()
			if err != nil {
				return err
			}
			tier := cur.Tier
			if tier == "" {
				tier = "-"
			}
			profile := cur.ProfileName
			if profile == "" {
				profile = "(unsaved)"
			}
			fmt.Fprintf(out, "Email:    %s\nTier:     %s\nSaved as: %s\n", cur.Email, tier, profile)
			return nil
		},
	}
}
