// Command editor-files builds the editor files of this checkout:
//
//	go run ./tools/release/editor-files <level-dir> <tools-dir>
//
// It is the one place the two editor modules are built (release.BuildEditorFiles),
// shared by tools/release/build.sh, which zips the folders into the release
// assets, and by the source mode of the Studio's engine development.
package main

import (
	"fmt"
	"os"

	"github.com/weakpixel/engine/support/release"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: editor-files <level-dir> <tools-dir>")
		os.Exit(2)
	}
	if err := release.BuildEditorFiles(".", os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
