// Package worldcheck checks the scripts that worlds name: that the library's
// Enter and Leave take the arguments the engine gives them.
package worldcheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"strings"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/asset/library"
)

// hooks are the functions of a world's script with their parameters.
var hooks = map[string][]string{"Enter": {"from", "spawn"}, "Leave": {"to"}}

// Findings returns an error for every world under fsys whose script has an
// Enter or Leave with another number of parameters, and a warning for one
// whose script has neither. A script that is not there, a world that does not
// decode and a script that does not parse are for other checks.
func Findings(fsys fs.FS) ([]library.Finding, error) {
	var out []library.Finding
	err := fs.WalkDir(fsys, ".", func(key string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || library.KindOf(key) != library.KindWorld {
			return err
		}
		data, err := fs.ReadFile(fsys, key)
		if err != nil {
			return err
		}
		if f, err := worldfile.Decode(data); err == nil && f.Script != "" {
			out = append(out, checkScript(fsys, key, f.Script)...)
		}
		return nil
	})
	return out, err
}

// checkScript checks the library script of the world key.
func checkScript(fsys fs.FS, key, script string) []library.Finding {
	files, err := fs.Glob(fsys, path.Join(script, "*.gs"))
	if err != nil || len(files) == 0 {
		return nil
	}
	var out []library.Finding
	found := false
	for _, name := range files {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, data, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || hooks[fn.Name.Name] == nil {
				continue
			}
			found = true
			if n := fn.Type.Params.NumFields(); n != len(hooks[fn.Name.Name]) {
				out = append(out, library.Finding{Severity: library.Error, Path: name,
					Msg: fmt.Sprintf("line %d: %s has %d parameters: the script of a world (%s) has %s(%s)", fset.Position(fn.Pos()).Line, fn.Name.Name, n, key, fn.Name.Name, strings.Join(hooks[fn.Name.Name], ", "))})
			}
		}
	}
	if !found {
		out = append(out, library.Finding{Severity: library.Warning, Path: key,
			Msg: fmt.Sprintf("script %q has neither Enter(from, spawn) nor Leave(to), so it does nothing", script)})
	}
	return out
}
