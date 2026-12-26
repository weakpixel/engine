// Package engine_test runs the examples of the guide's language page.
package engine_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/weakpixel/engine/goscript"
)

const languagePage = "goscript.md"

// example matches a script of the page and the output block below it.
var example = regexp.MustCompile("(?s)```go\n(.*?)```\n\n```text\n(.*?)```")

// TestLanguageExamples runs every script of the language page and compares
// what it prints with the page.
func TestLanguageExamples(t *testing.T) {
	page := readPage(t)
	found := example.FindAllStringSubmatch(page, -1)
	if n := strings.Count(page, "```go\n"); len(found) != n || n == 0 {
		t.Fatalf("%d of %d scripts show their output", len(found), n)
	}
	for _, m := range found {
		src, want := m[1], m[2]
		if got := run(t, src); got != want {
			t.Errorf("output:\n%s\nwant:\n%s\nof:\n%s", got, want, src)
		}
	}
}

// TestLanguageUnsupported checks the messages of the page's table.
func TestLanguageUnsupported(t *testing.T) {
	page := readPage(t)
	tests := []struct{ src, want string }{
		{"type T interface{}", "only struct types can be declared"},
		{"func f() { go f() }", "go statements are not supported: scripts are single-threaded"},
		{"func f() { defer f() }", "defer is not supported"},
		{"func f(x) { switch x.(type) {} }", "type switches are not supported"},
		{"func f() { fallthrough }", "fallthrough is not supported"},
	}
	for _, tt := range tests {
		_, err := goscript.Compile("demo.gs", []byte("package demo\n"+tt.src), goscript.NewEnv())
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q", tt.src, err, tt.want)
		}
		if !strings.Contains(page, "`"+tt.want+"`") {
			t.Errorf("the page does not name %q", tt.want)
		}
	}
}

func readPage(t *testing.T) string {
	t.Helper()
	page, err := os.ReadFile(languagePage)
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

// run loads src, which runs its init function, and returns what it prints.
func run(t *testing.T, src string) string {
	t.Helper()
	p, err := goscript.Compile("demo.gs", []byte(src), goscript.NewEnv())
	if err != nil {
		t.Errorf("%v\n%s", err, src)
		return ""
	}
	var out strings.Builder
	if _, err := goscript.New(goscript.Options{Output: &out}).Load(p); err != nil {
		t.Errorf("%v\n%s", err, src)
	}
	return out.String()
}
