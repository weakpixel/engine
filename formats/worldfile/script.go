package worldfile

import (
	"slices"
	"strings"
)

// checkScript reports a world script that is not the import path of a script
// library: <package>/lib/<name>, or lib/<name> at the asset root. Whether the
// library exists is for the checks that see the files.
func checkScript(e *errs, path, script string) {
	if script == "" {
		return
	}
	parts := strings.Split(script, "/")
	n := len(parts)
	if (n == 2 || n == 3) && parts[n-2] == "lib" && !slices.Contains(parts, "") && !strings.HasSuffix(script, ".gs") {
		return
	}
	e.add(path, "%q is not a script library: want its folder, <package>/lib/<name>", script)
}
