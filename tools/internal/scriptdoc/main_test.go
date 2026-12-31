package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateScriptAPI(t *testing.T) {
	root := t.TempDir()
	goscriptDir := filepath.Join(root, "goscript")
	apiDir := filepath.Join(root, "api")
	writeFile(t, goscriptDir, "builtin.go", `package goscript
type builtinSpec struct { name, signature, doc string }
type collectionSpec struct { name, doc, gs string }
var builtinSpecs = [...]builtinSpec{
	{"len", "len(value) int", "Returns the length."},
}
var collectionSpecs = [...]collectionSpec{
	{"List type", "Lists hold script values.", "items := list{1, 2}\nitems = append(items, 3)"},
	{"Dict type", "Dictionaries map keys to values.", "scores := dict{\"red\": 2}"},
}
`)
	writeFile(t, apiDir, "math.go", `package api
import "github.com/weakpixel/engine/game"

// addInternal adds two script numbers.
//
// +script:export:ns=math,name=Add
func addInternal(_ *game.Context, left, right float64) (float64, error) { return left + right, nil }

// This Go helper is not visible to scripts.
func helper() {}
`)
	writeFile(t, apiDir, "prefab.go", `package api
import "github.com/weakpixel/engine/game"

// Spawns a prefab with component overrides.
//
// +script:export:ns=prefab,name=Spawn
func spawn(_ *game.Context, key string, overrides ...any) error { return nil }
`)
	writeFile(t, apiDir, "collision.go", `package api
import (
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/game"
)

// Returns collision categories.
//
// +script:export:ns=collision,name=Echo
func echo(_ *game.Context, value collision.Categories) collision.Categories { return value }
`)

	data, err := Generate(goscriptDir, apiDir)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"# Goscript API reference",
		"This page lists built-in functions, the `list` and `dict` collection forms, and engine namespace calls available to `.gs` scripts.",
		"## Built-in functions",
		"`len`",
		"Returns the length.",
		"## List type",
		"Lists hold script values.",
		"items := list{1, 2}",
		"## Dict type",
		"Dictionaries map keys to values.",
		`scores := dict{"red": 2}`,
		"## `math` namespace",
		"`math.Add`",
		"math.Add adds two script numbers.",
		"math.Add(left float, right float) float",
		"## `prefab` namespace",
		"prefab.Spawn(key string, overrides ...any)",
		"collision.Echo(value int) int",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated Markdown does not contain %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"helper", "func add(", "game.Context", "error)", "github.com/weakpixel"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("generated Markdown contains Go-only detail %q:\n%s", unwanted, text)
		}
	}
	if strings.Contains(text, "addInternal") {
		t.Error("generated documentation includes the Go implementation name")
	}
	again, err := Generate(goscriptDir, apiDir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, again) {
		t.Error("generation is not deterministic")
	}
}

func TestGenerateMalformedSource(t *testing.T) {
	root := t.TempDir()
	goscriptDir := filepath.Join(root, "goscript")
	apiDir := filepath.Join(root, "api")
	writeFile(t, goscriptDir, "builtin.go", `package goscript
var builtinSpecs = [...]struct{ name, signature, doc string }{}
`)
	writeFile(t, apiDir, "bad.go", "package api\nfunc Broken( {\n")
	if _, err := Generate(goscriptDir, apiDir); err == nil {
		t.Fatal("Generate succeeded for malformed source")
	}
}

func TestGenerateRejectsInvalidMarker(t *testing.T) {
	root := t.TempDir()
	goscriptDir := filepath.Join(root, "goscript")
	apiDir := filepath.Join(root, "api")
	writeFile(t, goscriptDir, "builtin.go", `package goscript
var builtinSpecs = [...]struct{ name, signature, doc string }{}
`)
	writeFile(t, apiDir, "bad.go", `package api
// +script:export:nope=value
func F() {}
`)
	if _, err := Generate(goscriptDir, apiDir); err == nil {
		t.Fatal("Generate succeeded for invalid marker")
	}
}

func TestRepositoryScriptExports(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	goscriptDir := filepath.Join(root, "goscript")
	apiDir := filepath.Join(root, "runtime", "script", "api")
	functions, err := collectScriptFunctions(apiDir)
	if err != nil {
		t.Fatal(err)
	}
	builtins, err := collectBuiltins(goscriptDir)
	if err != nil {
		t.Fatal(err)
	}
	collections, err := collectCollections(goscriptDir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Generate(goscriptDir, apiDir)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, fn := range functions {
		heading := "### `" + fn.namespace + "." + fn.name + "`"
		if !strings.Contains(text, heading) {
			t.Errorf("reference is missing %s", heading)
		}
	}
	for _, item := range builtins {
		if !strings.Contains(text, "### `"+item.name+"`") {
			t.Errorf("reference is missing builtin %s", item.name)
		}
	}
	for _, item := range collections {
		if !strings.Contains(text, "## "+item.name+"\n\n") {
			t.Errorf("reference is missing collection section %s", item.name)
		}
		if !strings.Contains(text, item.doc) || !strings.Contains(text, item.gs) {
			t.Errorf("reference is missing collection documentation for %s", item.name)
		}
	}
}

func TestWriteNoop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.md")
	if err := writeNoop(path, []byte("first\n")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeNoop(path, []byte("first\n")); err != nil {
		t.Fatal(err)
	}
	infoAgain, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(infoAgain.ModTime()) {
		t.Error("unchanged output was rewritten")
	}
}
