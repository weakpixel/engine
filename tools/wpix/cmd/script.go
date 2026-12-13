package cmd

import (
	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/scriptcheck"
	"github.com/weakpixel/engine/tools/internal/scriptfmt"
)

func newScriptCmd() *cobra.Command {
	cmd := cli.Group(&cobra.Command{
		Use:   "script",
		Short: "Work with goscript files",
	})
	cmd.AddCommand(newScriptFmtCmd(), newScriptCheckCmd())
	return cmd
}

func newScriptCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check [paths...]",
		Short: "Check .gs files without writing build output",
		Long: "check compiles .gs files and reports errors. Directories are searched recursively; files in a library\n" +
			"directory are compiled together. Engine APIs are discovered from source. Component names and fields,\n" +
			"imports, and runtime-only registrations that cannot be discovered are reported as warnings.",
		Args: cli.Args(cobra.ArbitraryArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			return scriptcheck.Check(args, cmd.ErrOrStderr())
		},
	}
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
