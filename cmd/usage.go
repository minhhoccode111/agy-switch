package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/minhhoccode111/agy-switch/internal/app"
	"github.com/spf13/cobra"
)

func newUsageCmd(svc Service, out io.Writer) *cobra.Command {
	var asJSON, all bool
	cmd := &cobra.Command{
		Use:   "usage [name]",
		Short: "Show quota usage (active account by default)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if all && len(args) == 1 {
				return errors.New("cannot use --all with an account name")
			}
			name := ""
			if len(args) == 1 {
				if args[0] == "" {
					return errors.New("account name cannot be empty")
				}
				name = args[0]
			} else if !all {
				cur, err := svc.Current()
				if err != nil {
					if errors.Is(err, app.ErrNotSignedIn) {
						return fmt.Errorf("%w (use --all to check saved accounts)", err)
					}
					return err
				}
				if cur.ProfileName == "" {
					return errors.New("active agy account is not saved; save it with: agy-switch save <name>, or use --all")
				}
				name = cur.ProfileName
			}
			entries, err := svc.Usage(cmd.Context(), name)
			if err != nil {
				return err
			}
			if asJSON {
				err = writeUsageJSON(out, entries)
			} else {
				err = writeUsageTable(out, entries)
			}
			if err != nil {
				return err
			}

			var failed []string
			for _, e := range entries {
				if e.Err != nil {
					failed = append(failed, e.Name)
				}
			}
			if len(failed) > 0 {
				return fmt.Errorf("failed to get usage for: %s", strings.Join(failed, ", "))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "output JSON")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "show usage for all saved accounts")
	return cmd
}

func percent(fraction float64) int {
	return int(math.Round(fraction * 100))
}

func formatReset(raw string) string {
	if raw == "" {
		return "-"
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return t.Local().Format("2006-01-02 15:04 MST")
}

var tableCellReplacer = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

func tableCell(s string) string {
	return tableCellReplacer.Replace(s)
}

func writeUsageTable(out io.Writer, entries []app.UsageEntry) error {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ACCOUNT\tEMAIL\tGROUP\tWINDOW\tREMAINING\tRESETS")
	for _, e := range entries {
		name := tableCell(e.Name)
		email := tableCell(e.Email)
		if email == "" {
			email = "-"
		}
		if e.Err != nil {
			fmt.Fprintf(tw, "%s\t%s\tERROR\t-\t-\t%s\n", name, email, tableCell(e.Err.Error()))
			continue
		}
		if len(e.Usage.Groups) == 0 {
			fmt.Fprintf(tw, "%s\t%s\t-\t-\t-\t-\n", name, email)
			continue
		}
		for _, g := range e.Usage.Groups {
			groupName := tableCell(g.Name)
			if len(g.Buckets) == 0 {
				fmt.Fprintf(tw, "%s\t%s\t%s\t-\t-\t-\n", name, email, groupName)
				continue
			}
			for _, b := range g.Buckets {
				window := tableCell(b.Window)
				if window == "" {
					window = "-"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d%%\t%s\n",
					name, email, groupName, window, percent(b.RemainingFraction), tableCell(formatReset(b.ResetTime)))
			}
		}
	}
	return tw.Flush()
}

type usageJSONOutput struct {
	Accounts []usageJSONAccount `json:"accounts"`
}

type usageJSONAccount struct {
	Name   string           `json:"name"`
	Email  string           `json:"email"`
	Tier   string           `json:"tier,omitempty"`
	Active bool             `json:"active"`
	Error  string           `json:"error,omitempty"`
	Groups []usageJSONGroup `json:"groups,omitempty"`
}

type usageJSONGroup struct {
	Name    string            `json:"name"`
	Buckets []usageJSONBucket `json:"buckets"`
}

type usageJSONBucket struct {
	ID                string  `json:"id"`
	Name              string  `json:"name,omitempty"`
	Window            string  `json:"window"`
	RemainingPercent  int     `json:"remaining_percent"`
	RemainingFraction float64 `json:"remaining_fraction"`
	ResetTime         string  `json:"reset_time,omitempty"`
}

func writeUsageJSON(out io.Writer, entries []app.UsageEntry) error {
	doc := usageJSONOutput{Accounts: make([]usageJSONAccount, 0, len(entries))}
	for _, e := range entries {
		acc := usageJSONAccount{
			Name:   e.Name,
			Email:  e.Email,
			Tier:   e.Tier,
			Active: e.Active,
		}
		if e.Err != nil {
			acc.Error = e.Err.Error()
		}
		for _, g := range e.Usage.Groups {
			jg := usageJSONGroup{Name: g.Name, Buckets: make([]usageJSONBucket, 0, len(g.Buckets))}
			for _, b := range g.Buckets {
				jg.Buckets = append(jg.Buckets, usageJSONBucket{
					ID:                b.ID,
					Name:              b.Name,
					Window:            b.Window,
					RemainingPercent:  percent(b.RemainingFraction),
					RemainingFraction: b.RemainingFraction,
					ResetTime:         b.ResetTime,
				})
			}
			acc.Groups = append(acc.Groups, jg)
		}
		doc.Accounts = append(doc.Accounts, acc)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}
