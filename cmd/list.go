package cmd

import (
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/minhhoccode111/agy-switch/internal/app"
	"github.com/spf13/cobra"
)

// newListCmd builds `list` (alias `ls`), which prints saved profiles in a
// NAME/EMAIL/TIER/ACTIVE table sorted by name. An empty store prints a save
// hint instead of headers. The active row is marked with "*" by matching the
// live login's email; ErrNotSignedIn is treated as "no active row", while other
// Current errors abort. Missing email/tier cells render as "-". Tabwriter flush
// errors are returned.
func newListCmd(svc Service, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List saved accounts",
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			profiles, err := svc.ListProfiles()
			if err != nil {
				return err
			}
			if len(profiles) == 0 {
				fmt.Fprintln(out, "No saved accounts. Save one with: agy-switch save <name>")
				return nil
			}

			activeEmail := ""
			cur, err := svc.Current()
			if err == nil {
				activeEmail = cur.Email
			} else if !errors.Is(err, app.ErrNotSignedIn) {
				return err
			}

			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tEMAIL\tTIER\tACTIVE")
			for _, p := range profiles {
				active := ""
				if activeEmail != "" && p.Email == activeEmail {
					active = "*"
				}
				email := p.Email
				if email == "" {
					email = "-"
				}
				tier := p.Tier
				if tier == "" {
					tier = "-"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", p.Name, email, tier, active)
			}
			return tw.Flush()
		},
	}
}
