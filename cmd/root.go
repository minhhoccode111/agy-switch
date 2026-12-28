// Package cmd wires the agy-switch Cobra command tree and terminal output.
//
// Commands are thin: they parse flags/arguments, resolve account names (for
// example the default `usage` target is the active profile), call Service, and
// format output. Service is an interface so command tests can inject a fake
// instead of a real keyring or agy process; account logic lives in internal/app.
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

// Service is the account operations the CLI needs, normally *app.Manager.
// Methods without a context only touch local keyring/disk state; Login and
// Usage take the command context so SIGINT/SIGTERM stops agy child processes
// and lets Manager restore the live credential before returning.
type Service interface {
	// Current returns the live agy account and its matching saved profile name.
	Current() (app.Current, error)
	// ListProfiles returns all saved profiles sorted by name.
	ListProfiles() ([]app.Profile, error)
	// Save snapshots the signed-in account as name, overwriting only with force.
	Save(ctx context.Context, name string, force bool) (app.Profile, error)
	// Use switches the live agy slot to the saved profile name.
	Use(ctx context.Context, name string) (app.Profile, error)
	// Login runs agy's login flow and saves the result as name, restoring the
	// previous login if login fails; force overwrites an existing profile.
	Login(ctx context.Context, name string, noBrowser, force bool) (app.Profile, error)
	// Remove deletes a saved profile without signing out the live session.
	Remove(name string) error
	// Usage checks quota for name, or for every saved profile when name is
	// empty, restoring the live credential before returning.
	Usage(ctx context.Context, name string) ([]app.UsageEntry, error)
}

// NewRootCmd builds the agy-switch command tree.
//
// The root command is runnable: bare `agy-switch` opens the interactive account
// picker (same as `use` with no argument). version defaults to "dev" when empty
// and is exposed both via the `version` subcommand and `-v`/`--version`, whose
// output template prints only the version string. Cobra's usage/error output is
// silenced so main owns error formatting; root.SetOut routes version/help output
// to out. picker and out are shared by root and the use subcommand.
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
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInteractiveUse(cmd.Context(), svc, picker, out)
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

// runInteractiveUse lists saved profiles, marks the active one by email, asks
// picker to choose a profile, then switches with Service.Use and prints the
// result. It returns app.ErrNoProfiles when nothing is saved, tolerates
// ErrNotSignedIn from Current (nothing is marked active), and treats
// ui.ErrCancelled as a quiet success with no output. Other errors propagate and
// nothing is switched.
func runInteractiveUse(ctx context.Context, svc Service, picker ui.Picker, out io.Writer) error {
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
	name, err := picker.Pick(ctx, "Switch agy account", options)
	if err != nil {
		if errors.Is(err, ui.ErrCancelled) {
			return nil
		}
		return err
	}
	p, err := svc.Use(ctx, name)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Switched to %s\n", formatProfile(p))
	return nil
}

// formatProfile renders a profile for picker labels and success messages:
// "name" when no email is known, "name — email (tier)" when a tier exists, and
// "name — email" otherwise.
func formatProfile(p app.Profile) string {
	if p.Email == "" {
		return p.Name
	}
	if p.Tier != "" {
		return fmt.Sprintf("%s — %s (%s)", p.Name, p.Email, p.Tier)
	}
	return fmt.Sprintf("%s — %s", p.Name, p.Email)
}
