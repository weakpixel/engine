package scriptfmt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "nested")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"main.gs":           "package main\nfunc Update(dt){print(dt)}",
		"nested/other.gs":   "package other\nfunc Run(){print(1+2)}",
		"nested/ignored.go": "package ignored\nfunc Keep( ){ }",
	}
	for name, src := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := Format([]string{dir}); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{
		"main.gs":           "package main\n\nfunc Update(dt) { print(dt) }\n",
		"nested/other.gs":   "package other\n\nfunc Run() { print(1 + 2) }\n",
		"nested/ignored.go": "package ignored\nfunc Keep( ){ }",
	} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestFormatExplicitFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one.gs")
	if err := os.WriteFile(path, []byte("package one\nfunc Run( ){ }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Format([]string{path}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "package one\n\nfunc Run() {}\n"; string(got) != want {
		t.Fatalf("formatted source = %q, want %q", got, want)
	}
}

func TestFormatErrorsArePathQualifiedAndCollected(t *testing.T) {
	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid.gs")
	valid := filepath.Join(dir, "valid.gs")
	if err := os.WriteFile(invalid, []byte("package invalid\nfunc {"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(valid, []byte("package valid\nfunc Run( ){ }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := Format([]string{dir, filepath.Join(dir, "missing.gs")})
	if err == nil {
		t.Fatal("Format returned nil, want errors")
	}
	for _, path := range []string{invalid, filepath.Join(dir, "missing.gs")} {
		if !strings.Contains(err.Error(), path) {
			t.Errorf("error %q does not name %q", err, path)
		}
	}
	got, readErr := os.ReadFile(valid)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if want := "package valid\n\nfunc Run() {}\n"; string(got) != want {
		t.Errorf("valid file after other errors = %q, want %q", got, want)
	}
}

func TestFormatRejectsExplicitNonGoFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("not source"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Format([]string{path})
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("Format error = %v, want path-qualified extension error", err)
	}
}

func TestFormatDoesNotRewriteFormattedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.gs")
	src := []byte("package main\n\nfunc Run() {}\n")
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2020, time.January, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}

	if err := Format([]string{path}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(stamp) {
		t.Errorf("modification time = %s, want unchanged %s", info.ModTime(), stamp)
	}
}

func TestFormatDefaultsToCurrentDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.gs"), []byte("package main\nfunc Run( ){ }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	if err := Format(nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "main.gs"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "package main\n\nfunc Run() {}\n"; string(got) != want {
		t.Fatalf("formatted source = %q, want %q", got, want)
	}
}
