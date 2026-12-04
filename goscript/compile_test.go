package goscript

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/compile/*.golden from the compiler's output")

// TestCompileGolden compiles each testdata/compile/*.gs and compares the
// disassembly with the .golden file next to it. Run with -update after an
// intended change to the generated code, and review the diff.
func TestCompileGolden(t *testing.T) {
	files, err := filepath.Glob("testdata/compile/*.gs")
	if err != nil || len(files) == 0 {
		t.Fatalf("no golden sources: %v", err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			prog, err := Compile(filepath.Base(file), src, testEnv)
			if err != nil {
				t.Fatal(err)
			}
			var b strings.Builder
			prog.disasm(&b)
			golden := strings.TrimSuffix(file, ".gs") + ".golden"
			if *update {
				if err := os.WriteFile(golden, []byte(b.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			if b.String() != string(want) {
				t.Errorf("disassembly differs from %s (run with -update to accept):\n%s", golden, b.String())
			}
		})
	}
}
