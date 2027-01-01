package script

import (
	"fmt"
	"strings"

	"github.com/weakpixel/engine/runtime/asset/library"
)

// PackageBehavior is the package clause of a behavior: a script a Script
// component names. Any other package name makes the file a script library,
// which must live in a library folder of that name (see [LibraryOf]).
const PackageBehavior = "behavior"

// packageSystem was the package clause of a script system, which is now a
// struct type of a library ([System]). The name stays reserved, so an old
// file gets a message that says what to do instead of "package system:
// unknown".
const packageSystem = "system"

// packageMain is the package clause of game.gs, the file of a script-only
// game ([github.com/weakpixel/engine/game/scriptgame]): no library, behavior or
// other script may use it.
const packageMain = "main"

// errSystemFile is the message for a file with the old system clause.
func errSystemFile(path string) error {
	return fmt.Errorf("%s: package system: script systems are struct types in a library, see script.System", path)
}

// LibraryDir is the name of the folder that holds script libraries: each
// folder directly in it is one library, <package>/lib/<name>/*.gs, or
// lib/<name>/*.gs at the asset root.
const LibraryDir = "lib"

// LibraryOf reports whether the script file at path is in a library folder
// and returns the library's name, the folder it is in. "global/lib/combat/
// combat.gs" is in library "combat"; "global/lib/combat.gs" and
// "global/lib/combat/ai/x.gs" are in a library folder but not in a library
// (name "", ok true): libraries hold files directly, one folder each.
func LibraryOf(path string) (name string, inLib bool) {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p != LibraryDir || i > 1 {
			continue
		}
		// lib/ is the first folder (asset root) or the second (in a package).
		rest := parts[i+1:]
		if len(rest) == 2 {
			return rest[0], true
		}
		return "", true
	}
	return "", false
}

// checkFileKind checks the package clause of the script at path against
// where the file is: behaviors outside library folders, a library in the
// folder of its name. It does not know how the file is used;
// [checkUse] does.
func checkFileKind(path, pkg string) error {
	lib, inLib := LibraryOf(path)
	switch {
	case library.IsTestScript(path) && !inLib:
		if pkg == library.TestPackage && strings.Count(path, "/") == 1 && strings.HasPrefix(path, library.TestPackage+"/") {
			return nil
		}
		if p, err := TestPackageOf(path); err == nil {
			return fmt.Errorf("%s: package %s: a test file in %s/ starts with package %s", path, pkg, p, library.TestPackage)
		}
		return errTestPlace(path)
	case inLib && lib == "":
		return fmt.Errorf("%s: a library folder holds one folder per library: put the file in %s/<name>/", path, LibraryDir)
	case pkg == packageSystem:
		return errSystemFile(path)
	case pkg == packageMain:
		return fmt.Errorf("%s: package main is reserved for the game's game.gs", path)
	case inLib && pkg == PackageBehavior:
		return fmt.Errorf("%s: package %s: behaviors do not belong in a library folder", path, pkg)
	case inLib && pkg != lib:
		return fmt.Errorf("%s: package %s: a file of library %s starts with package %s", path, pkg, lib, lib)
	case !inLib && pkg != PackageBehavior:
		return fmt.Errorf("%s: package %s: a script starts with package behavior; a library goes in <package>/%s/%s/", path, pkg, LibraryDir, pkg)
	}
	return nil
}

// checkUse checks that a script used as a behavior has its package clause.
func checkUse(path, pkg string) error {
	if pkg == PackageBehavior {
		return nil
	}
	if pkg == packageSystem {
		return errSystemFile(path)
	}
	if _, inLib := LibraryOf(path); inLib {
		return fmt.Errorf("%s is a script library, not a behavior", path)
	}
	return fmt.Errorf("%s: package %s: a behavior starts with package behavior", path, pkg)
}
