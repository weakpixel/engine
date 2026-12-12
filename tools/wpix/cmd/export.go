package cmd

import (
	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/export"
)

func newExportCmd() *cobra.Command {
	var opts export.Options

	cmd := &cobra.Command{
		Use:   "export --target <target> [flags] [dir]",
		Short: "Write the folder that ships a script game",
		Long: "export writes the folder to ship for the script project in dir (default: the current folder).\n" +
			"A native target (linux_amd64, linux_arm64, darwin_amd64, darwin_arm64, windows_amd64,\n" +
			"windows_arm64) holds the wpix-runtime of that platform named after the project, game.gs and\n" +
			"the packed assets/. The web target holds a static site: the web build of wpix-runtime, game.gs\n" +
			"and the packed assets/. The programs come from the engine release that .weakpixel.json pins in\n" +
			"\"engine\", downloaded once into the user cache; WPIX_RUNTIME names a local wpix-runtime binary\n" +
			"for native targets instead.\n\n" +
			"The default output is build/export/<target>/ below the project and is replaced on every run; an\n" +
			"explicit -o must not exist or be empty.",
		Args: cli.Args(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				opts.Dir = args[0]
			}
			return export.Run(opts, cmd.OutOrStdout())
		},
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
	}

	cmd.Flags().StringVar(&opts.Target, "target", "", "web, or <os>_<arch> such as windows_amd64 (required)")
	_ = cmd.MarkFlagRequired("target")
	_ = cmd.RegisterFlagCompletionFunc("target", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return append([]string{export.WebTarget}, export.NativeTargets...), cobra.ShellCompDirectiveNoFileComp
	})
	cmd.Flags().StringVarP(&opts.Out, "out", "o", "", "output folder (default: build/export/<target>)")
	_ = cmd.MarkFlagDirname("out")

	return cmd
}
