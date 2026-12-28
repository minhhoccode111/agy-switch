package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/minhhoccode111/agy-switch/cmd"
	"github.com/minhhoccode111/agy-switch/internal/agy"
	"github.com/minhhoccode111/agy-switch/internal/app"
	"github.com/minhhoccode111/agy-switch/internal/keyring"
	"github.com/minhhoccode111/agy-switch/internal/session"
	"github.com/minhhoccode111/agy-switch/internal/ui"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	marker, err := session.DefaultMarker()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	svc := app.New(keyring.SystemStore{}, marker, agy.NewExecRunner())
	root := cmd.NewRootCmd(svc, ui.HuhPicker{}, os.Stdout, version)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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
