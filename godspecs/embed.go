// Package godspecs holds the GOD files of the engine's own components, as wpix
// gen writes them.
package godspecs

import "embed"

// Files are the GOD files, for a program that reads the definitions without an
// engine checkout or module, such as wpix in a script game.
//
//go:embed *.god.json
var Files embed.FS
