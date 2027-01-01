package cmd

import (
	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/runproject"
)

func newRunCmd() *cobra.Command {
	var opts runproject.Options

	cmd := &cobra.Command{
		Use:   "run [flags] [dir]",
		Short: "Run the game project in dir (default: the current folder)",
		Long: "run opens the game. A script project (game.gs, no go.mod) runs on the wpix-runtime of the engine\n" +
			"version that .weakpixel.json pins in \"engine\", downloaded once into the user cache; saved\n" +
			"changes of game.gs, game.json and the assets reload. A Go project runs with go run . in dir.\n" +
			"With --web a script project is served to a browser, with the same hot reload.\n" +
			"With --world a script project opens in that world, and stays there when it restarts.\n" +
			"With --shot it saves a picture and quits, without a visible window or a sound device; the exit code\n" +
			"is 1 when there is no picture or a script game reported an error. Linux needs a display for it:\n" +
			"without one, put xvfb-run -a in front.\n" +
			"With --script it does the same with a goscript file that is not part of the game: its Update(dt) runs in\n" +
			"every tick and calls auto.Shot, auto.Press, and auto.Exit or auto.Fail to end the game.\n\n" +
			"WPIX_RUNTIME names a local wpix-runtime binary and skips the download; WPIX_RELEASE_URL and\n" +
			"WPIX_CACHE change where releases come from and are kept. The exit code of the game is passed on.",
		Args: cli.Args(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				opts.Dir = args[0]
			}
			opts.Stdin, opts.Stdout, opts.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
			return runproject.Run(cmd.Context(), opts)
		},
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
	}

	cmd.Flags().BoolVar(&opts.Web, "web", false, "serve the game to a browser instead of opening a window (script projects)")
	cmd.Flags().StringVar(&opts.Addr, "addr", ":8080", "address of the web server, with --web")

	cmd.Flags().StringVar(&opts.World, "world", "", "asset key of a world to open instead of the game's own (script projects)")
	cmd.Flags().StringVar(&opts.Room, "room", "", "room of --world to open (default: the world's default room)")
	cmd.Flags().StringVar(&opts.Spawn, "spawn", "", "spawn point of the room to start on, with --world")

	opts.Shot.RegisterScript(cmd.Flags())

	return cmd
}
