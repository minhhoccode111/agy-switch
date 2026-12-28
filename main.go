// Command agy-switch switches between saved agy accounts and checks their
// quota by swapping credentials in the OS keyring.
//
// The binary is a thin wiring layer: session.DefaultMarker locates agy's
// session marker, session.DefaultLock locates the advisory flock file,
// keyring.SystemStore backs the keyring.Store interface, agy.NewExecRunner
// shells out to agy, and cmd.NewRootCmd builds the CLI on top of the
// app.Manager constructed from those adapters.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/minhhoccode111/agy-switch/cmd"
	"github.com/minhhoccode111/agy-switch/internal/agy"
	"github.com/minhhoccode111/agy-switch/internal/app"
	"github.com/minhhoccode111/agy-switch/internal/keyring"
	"github.com/minhhoccode111/agy-switch/internal/session"
	"github.com/minhhoccode111/agy-switch/internal/ui"
)

// version is set at build time with -ldflags "-X main.version=...".
// It defaults to "dev" for unversioned builds.
var version = "dev"

// resolveVersion returns the version shown by `agy-switch version` and
// `-v`/`--version`. An explicit ldflags version (anything other than empty or
// "dev") wins. Otherwise it falls back to the main module version embedded by
// `go install module@version` via debug.ReadBuildInfo, because go install does
// not apply Makefile ldflags; local "(devel)" builds without build info remain
// "dev".
func resolveVersion(ldflagsVersion string, buildInfo *debug.BuildInfo) string {
	if ldflagsVersion != "" && ldflagsVersion != "dev" {
		return ldflagsVersion
	}
	if buildInfo != nil && buildInfo.Main.Version != "" && buildInfo.Main.Version != "(devel)" {
		return buildInfo.Main.Version
	}
	if ldflagsVersion != "" {
		return ldflagsVersion
	}
	return "dev"
}

// main wires the production adapters, runs the CLI with a signal-aware
// context, and maps failures to exit codes.
//
// SIGINT and SIGTERM cancel the context passed to commands; once canceled,
// context.AfterFunc restores default OS signal handling so a second signal
// force-terminates immediately. Manager.Usage uses that context to stop
// swapping credentials and restore the originally active agy login before
// returning; main exits 130 on cancellation, printing the plain "interrupted"
// message when the cancellation was the only error or the full error when
// cleanup produced additional details. Other failures print "Error: <err>" and
// exit 1. DefaultMarker or DefaultLock failures abort before running any
// command.
func main() {
	marker, err := session.DefaultMarker()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	lock, err := session.DefaultLock()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	svc := app.New(keyring.SystemStore{}, marker, agy.NewExecRunner(), lock)
	buildInfo, _ := debug.ReadBuildInfo()
	root := cmd.NewRootCmd(svc, ui.HuhPicker{}, os.Stdout, resolveVersion(version, buildInfo))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)
	if err := root.ExecuteContext(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			if err.Error() == context.Canceled.Error() {
				fmt.Fprintln(os.Stderr, "Error: interrupted")
			} else {
				fmt.Fprintln(os.Stderr, "Error:", err)
			}
			os.Exit(130)
		}
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
