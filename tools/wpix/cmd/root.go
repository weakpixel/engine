// Package cmd is the command line of wpix: one subcommand per tool in
// tools/internal. The commands are:
//
//	wpix gen [package patterns]             generate Game Object code and the GOD file
//	wpix doc [flags] [inputs...]            merge GOD files; HTML, Markdown or merged GOD
//	wpix script fmt [paths...]              format goscript files
//	wpix anim validate|create ...           check and create *.anim.json definitions
//	wpix assets check|ls|catalog|pack|keys  check, list, catalog and pack an asset library
//	wpix tileset from-atlas [flags] <xml>   pack a texture atlas into a uniform-tile Tiled tileset
//	wpix schema [flags] [god inputs]        write JSON schemas for the game's JSON files
//	wpix framelog [--skip n] <frames.csv>   summarize a frame log
//	wpix serve [flags] <dir>                serve a browser build and push asset changes
//	wpix new [flags] <dir>                  create a game project
//	wpix run [flags] [dir]                  run the game project
//	wpix export --target t [flags] [dir]   write the folder that ships a script game
//	wpix eject [flags] [dir]                turn a script project into a Go module
//	wpix mcp [flags]                        serve the project to an AI agent (MCP over stdio)
//	wpix help [command]                     list the commands, or show one command's usage
//	wpix version                            print the module version
package cmd

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/weakpixel/engine/tools/internal/cli"
)

// Execute runs wpix with the arguments after the program name and returns
// the exit code: 0 ok, 1 failure, 2 usage error.
func Execute(args []string, stdout, stderr io.Writer) int {
	root := newRootCmd()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	return cli.Execute(root, stderr)
}

func newRootCmd() *cobra.Command {
	root := cli.Group(&cobra.Command{
		Use:   "wpix",
		Short: "Command-line tools of the Weakpixel engine",
		Long: "wpix runs the engine's tools. Run wpix help <command> for the usage of one.\n" +
			"Every command exits 0 on success, 1 on failure and 2 on a usage error.",
	})
	cli.AddVersion(root)
	root.AddCommand(
		newGenCmd(),
		newDocCmd(),
		newScriptCmd(),
		newAnimCmd(),
		newAssetsCmd(),
		newTilesetCmd(),
		newSchemaCmd(),
		newFramelogCmd(),
		newServeCmd(),
		newNewCmd(),
		newRunCmd(),
		newTestCmd(),
		newExportCmd(),
		newEjectCmd(),
		newMCPCmd(),
	)
	return root
}
