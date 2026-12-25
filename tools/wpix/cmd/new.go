package cmd

import (
	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/newgame"
)

func newNewCmd() *cobra.Command {
	var opts newgame.Options

	cmd := &cobra.Command{
		Use:   "new [flags] <dir>",
		Short: "Create a script game, or with --go a Go module, that runs and opens in the editor",
		Long: "new creates a script project in <dir>: game.json, game.gs, an assets folder with a player that walks, a\n" +
			"start world and input bindings, and a .weakpixel.json that pins this engine version. It needs\n" +
			"no Go: wpix run opens it. With --go it creates a Go module instead: a window, one room with a\n" +
			"player that walks, a test, the editor and browser builds, a Makefile and a README, then runs\n" +
			"git init, go mod tidy, go generate ./... and go build ./... in it.",
		Args: cli.Args(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Dir = args[0]
			return newgame.Run(opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
	}

	cmd.Flags().BoolVar(&opts.Go, "go", false, "create a Go module instead of a script project")
	cmd.Flags().StringVar(&opts.Module, "module", "", "module path, with --go (default: the base name of <dir>)")
	cmd.Flags().StringVar(&opts.Replace, "replace", "", `with --go: add "replace github.com/weakpixel/engine => path" (an engine checkout)`)
	_ = cmd.MarkFlagDirname("replace")
	cmd.Flags().BoolVar(&opts.Force, "force", false, "write into a directory that is not empty (existing files are never overwritten)")
	cmd.Flags().BoolVar(&opts.NoGit, "no-git", false, "do not run git init")
	cmd.Flags().BoolVar(&opts.NoRun, "no-run", false, "with --go: only write the files: no git init, go mod tidy, go generate or go build")

	return cmd
}
