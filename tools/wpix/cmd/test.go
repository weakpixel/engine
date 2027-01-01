package cmd

import (
	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/runproject"
)

func newTestCmd() *cobra.Command {
	var opts runproject.TestOptions
	cmd := &cobra.Command{
		Use:   "test [flags] [dir]",
		Short: "Run the tests of the script game in dir (default: the current folder)",
		Long: "test runs the functions TestName(t) in the files *_test.gs of a script project (game.gs, no\n" +
			"go.mod): those in assets/tests/, and those next to the script library they test. Each test gets\n" +
			"a new game without a window. They run on the wpix-runtime of the engine version that\n" +
			".weakpixel.json pins, like wpix run.\n\n" +
			"With --shots the pictures that the tests take with t.Shot are saved; the run then needs a display\n" +
			"(xvfb-run -a on a Linux machine without one), but shows no window.\n\n" +
			"Exit codes: 0 all tests passed, 1 a test failed, did not compile or none was found, 2 a usage\n" +
			"error.",
		Args: cli.Args(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				opts.Dir = args[0]
			}
			opts.Stdin, opts.Stdout, opts.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
			return runproject.Test(cmd.Context(), opts)
		},
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
	}
	cmd.Flags().StringVar(&opts.Run, "run", "", "run only the tests whose name matches this regular expression")
	cmd.Flags().BoolVarP(&opts.Verbose, "verbose", "v", false, "list the tests that passed too, and what they printed")
	cmd.Flags().StringVar(&opts.Shots, "shots", "", "save the pictures of t.Shot in this `folder`, as <package>/<test>/<name>.png")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "write one JSON object per line instead of text, for other tools")
	return cmd
}
