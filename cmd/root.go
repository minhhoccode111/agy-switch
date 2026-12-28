// Package cmd wires the agy-switch CLI commands.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/minhhoccode111/agy-switch/internal/app"
	"github.com/minhhoccode111/agy-switch/internal/ui"
	"github.com/spf13/cobra"
)

// Service is the account operations the CLI needs.
type Service interface {
	Current() (app.Current, error)
	ListProfiles() ([]app.Profile, error)
	Save(name string, force bool) (app.Profile, error)
	Use(name string) (app.Profile, error)
	Login(ctx context.Context, name string, noBrowser, force bool) (app.Profile, error)
	Remove(name string) error
	Usage(ctx context.Context, name string) ([]app.UsageEntry, error)
}

// NewRootCmd builds the agy-switch command tree.
func NewRootCmd(svc Service, picker ui.Picker, out io.Writer, version string) *cobra.Command {
	if version == "" {
		version = "dev"
	}
	root := &cobra.Command{
		Use:           "agy-switch",
		Short:         "Switch between agy accounts and check quota",
		Long:          "agy-switch saves multiple agy logins in the system keyring so you can switch between them and check their quota quickly.",
		Version:       version,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInteractiveUse(svc, picker, out)
		},
	}
	root.SetOut(out)
	root.SetVersionTemplate("{{.Version}}\n")
	root.AddCommand(
		newUseCmd(svc, picker, out),
		newListCmd(svc, out),
		newCurrentCmd(svc, out),
		newSaveCmd(svc, out),
		newLoginCmd(svc, out),
		newRemoveCmd(svc, out),
		newUsageCmd(svc, out),
		newVersionCmd(out, version),
	)
	return root
}

func runInteractiveUse(svc Service, picker ui.Picker, out io.Writer) error {
	profiles, err := svc.ListProfiles()
	if err != nil {
		return err
	}
	if len(profiles) == 0 {
		return app.ErrNoProfiles
	}

	activeEmail := ""
	cur, err := svc.Current()
	if err == nil {
		activeEmail = cur.Email
	} else if !errors.Is(err, app.ErrNotSignedIn) {
		return err
	}

	options := make([]ui.Option, 0, len(profiles))
	for _, p := range profiles {
		label := formatProfile(p)
		if activeEmail != "" && p.Email == activeEmail {
			label += " (active)"
		}
		options = append(options, ui.Option{Label: label, Value: p.Name})
	}
	name, err := picker.Pick("Switch agy account", options)
	if err != nil {
		if errors.Is(err, ui.ErrCancelled) {
			return nil
		}
		return err
	}
	p, err := svc.Use(name)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Switched to %s\n", formatProfile(p))
	return nil
}

func formatProfile(p app.Profile) string {
	if p.Email == "" {
		return p.Name
	}
	if p.Tier != "" {
		return fmt.Sprintf("%s — %s (%s)", p.Name, p.Email, p.Tier)
	}
	return fmt.Sprintf("%s — %s", p.Name, p.Email)
}
