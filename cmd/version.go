package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// newVersionCmd builds `version`, which prints the build version followed by a
// newline. An empty version (unversioned build) defaults to "dev" to match the
// root command's --version output.
func newVersionCmd(out io.Writer, version string) *cobra.Command {
	if version == "" {
		version = "dev"
	}
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Fprintln(out, version)
		},
	}
}
