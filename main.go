package main

import (
	"fmt"
	"os"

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
	svc := app.New(keyring.SystemStore{}, session.DefaultMarker(), agy.NewExecRunner())
	root := cmd.NewRootCmd(svc, ui.HuhPicker{}, os.Stdout, version)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
