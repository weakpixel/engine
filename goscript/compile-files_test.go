package goscript

import (
	"strings"
	"testing"
)

func TestCompileFiles(t *testing.T) {
	files := []SourceFile{
		{Name: "a.gs", Src: []byte("package lib\n\nvar A = b() + 1\n\nfunc F() { return B + helper() }\n\nfunc Boom() { return 1 / zero }\n")},
		{Name: "b.gs", Src: []byte("package lib\n\nvar B = 10\nvar zero = 0\n\nfunc b() { return B }\n\nfunc helper() { return A }\n\nvar Bad = list{}[3]\n")},
	}
	_, err := CompileFiles("lib", files, testEnv)
	if err != nil {
		t.Fatal(err)
	}
	// The init of b.gs fails: its position names b.gs.
	prog, _ := CompileFiles("lib", files, testEnv)
	_, err = New(Options{}).Load(prog)
	if err == nil || !strings.Contains(err.Error(), "b.gs:10:") {
		t.Fatalf("Load error = %v, want one in b.gs:10", err)
	}

	files[1].Src = []byte("package lib\n\nvar B = 10\nvar zero = 0\n\nfunc b() { return B }\n\nfunc helper() { return A }\n")
	prog, err = CompileFiles("lib", files, testEnv)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	res, err := call(t, m, "F")
	if err != nil || formatValues(res) != "21" {
		t.Fatalf("F = %v, %v; want 21", res, err)
	}
	if _, err := call(t, m, "Boom"); err == nil || !strings.Contains(err.Error(), "a.gs:7:") {
		t.Fatalf("Boom error = %v, want one in a.gs:7", err)
	}

	errs := []struct {
		name  string
		files []SourceFile
		want  string
	}{
		{"package mismatch", []SourceFile{{"a.gs", []byte("package lib\n")}, {"b.gs", []byte("package other\n")}},
			"b.gs:1:9: goscript: package other; expected package lib"},
		{"redeclared across files", []SourceFile{{"a.gs", []byte("package lib\nfunc F() {}\n")}, {"b.gs", []byte("package lib\nfunc F() {}\n")}},
			"b.gs:2:6: goscript: F redeclared in this block"},
		{"no files", nil, "no source files"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CompileFiles("lib", tt.files, testEnv)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
