// Command check enforces the release rules of doc/design/releases.md for the
// workflows:
//
//	go run ./tools/release/check title "<pull request title>"
//	go run ./tools/release/check version <tag>
//
// title checks the Conventional Commits form that release-please reads;
// version checks that a release tag is v0.N.M. It prints the reason and exits
// with status 1 when a check fails, 2 on wrong usage.
package main

import (
	"fmt"
	"os"

	"github.com/weakpixel/engine/tools/internal/releasecheck"
)

func main() {
	if len(os.Args) != 3 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "title":
		err = releasecheck.Title(os.Args[2])
	case "version":
		err = releasecheck.Version(os.Args[2])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "check:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: check title <pull request title> | check version <tag>")
	os.Exit(2)
}
