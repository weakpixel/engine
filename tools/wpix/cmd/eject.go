package cmd

import (
	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/eject"
)

func newEjectCmd() *cobra.Command {
	var opts eject.Options

	cmd := &cobra.Command{
		Use:   "eject [flags] [dir]",
		Short: "Turn a script project into a Go module that runs the same game.gs",
		Long: "eject adds a go.mod that requires the engine version .weakpixel.json pins, a main.go that loads\n" +
			"game.gs through the scriptgame package and opens the window, and an editor.go for the level\n" +
			"editor build, then runs go mod tidy. game.gs and the assets stay as they are; add Go systems\n" +
			"in main.go after Setup. It refuses a folder that already has a go.mod, and never overwrites a file.",
		Args: cli.Args(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				opts.Dir = args[0]
			}
			return eject.Run(opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
	}

	cmd.Flags().StringVar(&opts.Replace, "replace", "", `add "replace github.com/weakpixel/engine => path" (an engine checkout)`)
	_ = cmd.MarkFlagDirname("replace")
	cmd.Flags().BoolVar(&opts.NoTidy, "no-tidy", false, "only write the files: no go mod tidy")

	return cmd
}
