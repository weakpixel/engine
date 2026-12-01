package recipes_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fence matches a fenced go or json block of a recipe page.
var fence = regexp.MustCompile("(?ms)^```(go|json)\n(.*?)^```$")

// TestRecipeSnippets keeps every page honest: each go and json block of
// <slug>.md must appear, line for line, in <slug>_test.go, which compiles and
// runs it.
func TestRecipeSnippets(t *testing.T) {
	pages, err := filepath.Glob("*.md")
	if err != nil {
		t.Fatal(err)
	}
	recipes := 0
	for _, page := range pages {
		if page == "README.md" {
			continue
		}
		recipes++
		slug := strings.TrimSuffix(page, ".md")
		t.Run(slug, func(t *testing.T) {
			md, err := os.ReadFile(page)
			if err != nil {
				t.Fatal(err)
			}
			code, err := os.ReadFile(slug + "_test.go")
			if err != nil {
				t.Fatalf("%s has no test file: %v", page, err)
			}
			src := normalize(string(code))
			blocks := fence.FindAllStringSubmatch(string(md), -1)
			if len(blocks) == 0 {
				t.Fatalf("%s has no go or json block", page)
			}
			for _, b := range blocks {
				if !strings.Contains(src, normalize(b[2])) {
					t.Errorf("a %s block of %s is not in %s_test.go:\n%s", b[1], page, slug, b[2])
				}
			}
		})
	}
	if recipes == 0 {
		t.Fatal("no recipe pages found")
	}
}

// normalize drops the indentation and trailing spaces of every line and the
// blank lines around the text, so a block matches the code it was copied
// from, also from inside a test function.
func normalize(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// TestRecipesListed checks that the index links every recipe page.
func TestRecipesListed(t *testing.T) {
	index, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	pages, _ := filepath.Glob("*.md")
	for _, page := range pages {
		if page != "README.md" && !strings.Contains(string(index), "("+page+")") {
			t.Errorf("README.md does not link %s", page)
		}
	}
}
