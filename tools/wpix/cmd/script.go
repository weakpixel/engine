package cmd

import (
	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/scriptfmt"
)

func newScriptCmd() *cobra.Command {
	cmd := cli.Group(&cobra.Command{
		Use:   "runtime/script",
		Short: "Work with goscript files",
	})
	cmd.AddCommand(newScriptFmtCmd())
	return cmd
}

func newScriptFmtCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "fmt [paths...]",
		Short: "Format .gs files in place",
		Long: "fmt formats explicit .gs files and recursively formats .gs files in directories. Non-.gs files\n" +
			"found in directories are skipped. With no paths, it formats .gs files under the current directory.",
		Args: cli.Args(cobra.ArbitraryArgs),
		RunE: func(_ *cobra.Command, args []string) error {
			return scriptfmt.Format(args)
		},
	}
}
