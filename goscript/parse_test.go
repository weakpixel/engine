package goscript

import (
	"strings"
	"testing"
)

func TestPackageClause(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"named", "package combat\nfunc F() {}", "combat"},
		{"after comments", "// Doc.\n/* block */\npackage behavior\n", "behavior"},
		{"with semicolon", "package system; func Update(dt) {}", "system"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog, err := Compile("p.gs", []byte(tt.src), testEnv)
			if err != nil {
				t.Fatal(err)
			}
			if got := prog.Package(); got != tt.want {
				t.Fatalf("Package() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPackageClauseMissing(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"declaration first", "func f() {}", "p.gs:1:1: goscript: a script starts with a package clause"},
		{"after a comment", "// Doc.\nvar x = 1", "p.gs:2:1: goscript: a script starts with a package clause"},
		{"empty file", "", "p.gs:1:1: goscript: a script starts with a package clause"},
		{"clause without a name", "package\nfunc f() {}", "p.gs:2:1: goscript: expected 'IDENT'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compile("p.gs", []byte(tt.src), testEnv)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
