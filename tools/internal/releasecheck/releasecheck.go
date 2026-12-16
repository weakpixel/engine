// Package releasecheck holds the rules that the release workflow and the
// pull request checks enforce (doc/design/releases.md): pull request titles in
// the Conventional Commits form that release-please reads, and release
// versions that stay at major version 0.
package releasecheck

import (
	"fmt"
	"regexp"
	"strconv"
)

// Types are the commit types a pull request title may start with, in the
// order of the changelog sections of release-please-config.json. feat, fix and
// perf appear in the changelog; the others are hidden.
var Types = []string{"feat", "fix", "perf", "refactor", "docs", "test", "ci", "build", "deps", "chore"}

// titlePattern is <type>(<scope>)!: <summary>; the scope and the "!" of a
// breaking change are optional. The type alternatives are filled in from Types.
var titlePattern = func() *regexp.Regexp {
	alt := ""
	for i, t := range Types {
		if i > 0 {
			alt += "|"
		}
		alt += t
	}
	return regexp.MustCompile(`^(` + alt + `)(\([a-z0-9][a-z0-9/._-]*\))?!?: \S`)
}()

// Title reports whether a pull request title has the form
// "<type>(<scope>)!: <summary>", such as "feat(editor): capabilities in ready".
// The scope is a lower-case package or area name and is optional; "!" marks a
// breaking change. The error says what is wrong and shows the form.
func Title(title string) error {
	if titlePattern.MatchString(title) {
		return nil
	}
	return fmt.Errorf("pull request title %q is not \"<type>(<scope>)!: <summary>\": type is one of %v, the scope (a package or area) and \"!\" (a breaking change) are optional, for example \"feat(editor): capabilities in ready\"", title, Types)
}

// versionPattern is a release tag: v, then major.minor.patch.
var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Version reports whether tag is a release tag that the workflow may build:
// "v0.N.M". Versions stay at major 0 until the maintainer decides otherwise,
// so any other major version is an error.
func Version(tag string) error {
	m := versionPattern.FindStringSubmatch(tag)
	if m == nil {
		return fmt.Errorf("release tag %q is not v<major>.<minor>.<patch>", tag)
	}
	if major, _ := strconv.Atoi(m[1]); major != 0 {
		return fmt.Errorf("release tag %q has major version %d: versions stay at 0", tag, major)
	}
	return nil
}
