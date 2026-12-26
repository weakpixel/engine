package mcpserver

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// gameDir returns the editor package the game is built from for the
// document doc (an absolute path): editor.game when set, else the nearest
// directory with a package main at or above the document, up to the
// project root (doc/guide/project-file.md, editor.game).
func (p *Project) gameDir(doc string) (string, error) {
	if p.Game != "" {
		return p.Game, nil
	}
	root := filepath.Clean(p.Root)
	for dir := filepath.Dir(doc); ; dir = filepath.Dir(dir) {
		if isMainPackage(dir) {
			return dir, nil
		}
		if dir == root || !inside(root, dir) {
			break
		}
	}
	return "", errors.New("no package main at or above the document in the project: set editor.game in .weakpixel.json (doc/guide/project-file.md) or start the server with --game")
}

// inside reports whether dir is root or below it.
func inside(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// isMainPackage reports whether dir holds a non-test Go file of package
// main. Only the package clause of each file is parsed.
func isMainPackage(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.PackageClauseOnly)
		if err == nil && f.Name.Name == "main" {
			return true
		}
	}
	return false
}

// docGameDir resolves the editor package for a game_start path
// ("<file>" or "<world>#<room>").
func (t *tools) docGameDir(path string) (string, error) {
	file, _, _ := strings.Cut(path, "#")
	abs, _, err := t.p.AssetPath(file)
	if err != nil {
		return "", err
	}
	dir, err := t.p.gameDir(abs)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	return dir, nil
}
