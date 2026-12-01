package newgame

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestGettingStartedNamesTemplateFiles keeps the guide's tour of a new
// project (doc/guide/engine/getting-started.md) in step with the template:
// every path in the first column of its "The files" table must be a file the
// template writes.
func TestGettingStartedNamesTemplateFiles(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "doc", "guide", "engine", "getting-started.md"))
	if err != nil {
		t.Fatal(err)
	}
	paths := filesTablePaths(string(data))
	if len(paths) == 0 {
		t.Fatal(`getting-started.md has no "## The files" table`)
	}
	for _, p := range paths {
		if !templateHas(p) {
			t.Errorf("getting-started.md names %s, which the wpix new template does not write", p)
		}
	}
}

// filesTablePaths returns the backquoted paths in the first column of the
// table under the "## The files" heading.
func filesTablePaths(page string) []string {
	_, section, ok := strings.Cut(page, "\n## The files\n")
	if !ok {
		return nil
	}
	if i := strings.Index(section, "\n## "); i >= 0 {
		section = section[:i]
	}
	cell := regexp.MustCompile("^\\| `([^`]+)` \\|")
	var paths []string
	for line := range strings.SplitSeq(section, "\n") {
		if m := cell.FindStringSubmatch(line); m != nil {
			paths = append(paths, m[1])
		}
	}
	return paths
}

// templateHas reports whether the template holds p, as is or as p.tmpl.
func templateHas(p string) bool {
	for _, name := range []string{p, p + ".tmpl"} {
		if _, err := os.Stat(filepath.Join("template", filepath.FromSlash(name))); err == nil {
			return true
		}
	}
	return false
}
