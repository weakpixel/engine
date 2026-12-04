package goscript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRun runs each testdata/run/*.gs: Load (its initializers and init
// funcs), then main when the script declares one. What print wrote must
// equal the comment block that starts with "// Output:", like a Go
// example.
func TestRun(t *testing.T) {
	files, err := filepath.Glob("testdata/run/*.gs")
	if err != nil || len(files) == 0 {
		t.Fatalf("no scripts: %v", err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			want, ok := expectedOutput(string(src))
			if !ok {
				t.Fatal(`no "// Output:" comment`)
			}
			prog, err := Compile(filepath.Base(file), src, testEnv)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			m, err := New(Options{Output: &out}).Load(prog)
			if err != nil {
				t.Fatal(err)
			}
			if main := m.Func("main"); main != nil {
				if _, err := main.Call(nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			if got := out.String(); got != want {
				t.Fatalf("output:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// expectedOutput returns the lines of the "// Output:" comment block, each
// without its "// " prefix and newline-terminated.
func expectedOutput(src string) (string, bool) {
	_, block, ok := strings.Cut(src, "// Output:\n")
	if !ok {
		return "", false
	}
	var b strings.Builder
	for line := range strings.Lines(block) {
		line = strings.TrimRight(line, "\n")
		if !strings.HasPrefix(line, "//") {
			break
		}
		b.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "//"), " "))
		b.WriteString("\n")
	}
	return b.String(), true
}
