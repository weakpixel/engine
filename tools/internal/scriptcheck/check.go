// Package scriptcheck compiles goscript files without running project code.
package scriptcheck

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/weakpixel/engine/goscript"
)

type source struct {
	path string
	src  []byte
	pkg  string
}

// Check compiles explicit .gs files and .gs files found recursively under
// directories. Files in a directory with the same non-behavior package are
// compiled together. It reports uncertainty about runtime-registered
// components as warnings and returns compile and filesystem errors.
func Check(paths []string, warnings io.Writer) error {
	if warnings == nil {
		return errors.New("script checker: warnings writer is nil")
	}
	files, collectErr := collect(paths)
	if len(files) == 0 {
		if collectErr != nil {
			return collectErr
		}
		return errors.New("no .gs files found")
	}

	env, dynamicTypes, warningsToPrint, roots, methods, err := checkEnv(files)
	if err != nil {
		return err
	}
	groups := map[string][]source{}
	for _, file := range files {
		key := file.path
		if file.pkg != "behavior" {
			key = filepath.Dir(file.path) + "\x00" + file.pkg
		}
		groups[key] = append(groups[key], file)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	var errs []error
	writeWarning := func(format string, args ...any) {
		if _, err := fmt.Fprintf(warnings, format, args...); err != nil {
			errs = append(errs, fmt.Errorf("write script checker warning: %w", err))
		}
	}
	if collectErr != nil {
		errs = append(errs, collectErr)
	}
	for _, key := range keys {
		group := groups[key]
		slices.SortFunc(group, func(a, b source) int { return strings.Compare(a.path, b.path) })
		inputs := make([]goscript.SourceFile, 0, len(group))
		for _, file := range group {
			inputs = append(inputs, goscript.SourceFile{Name: file.path, Src: file.src})
		}
		name := group[0].path
		if len(group) > 1 {
			name = filepath.Dir(group[0].path)
		}
		if _, err := goscript.CompileFiles(name, inputs, env); err != nil {
			errs = append(errs, err)
		}
	}
	if err := checkWorldSelectors(files, methods); err != nil {
		errs = append(errs, err)
	}
	for _, path := range dynamicTypes {
		writeWarning("%s: warning: component API is not statically registered; component names and fields used here could not be verified\n", path)
	}
	for _, path := range dynamicHostFields(files, roots) {
		writeWarning("%s: warning: host field access may depend on runtime-registered components and could not be verified\n", path)
	}
	for _, warning := range warningsToPrint {
		writeWarning("%s\n", warning)
	}
	importPaths := make([]string, 0)
	for path := range scriptImports(files) {
		importPaths = append(importPaths, path)
	}
	slices.Sort(importPaths)
	for _, path := range importPaths {
		writeWarning("warning: imported script library %q is not resolved to its source; imported names used by these scripts could not be verified\n", path)
	}
	return errors.Join(errs...)
}

func collect(paths []string) ([]source, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	var files []string
	var errs []error
	seen := map[string]bool{}
	add := func(path string) {
		abs, err := filepath.Abs(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			return
		}
		if !seen[abs] {
			seen[abs] = true
			files = append(files, path)
		}
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if !info.IsDir() {
			if filepath.Ext(path) != ".gs" || !info.Mode().IsRegular() {
				errs = append(errs, fmt.Errorf("%s: expected a regular .gs file or directory", path))
				continue
			}
			add(path)
			continue
		}
		err = filepath.WalkDir(path, func(file string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				errs = append(errs, fmt.Errorf("%s: %w", file, walkErr))
				return nil
			}
			if !entry.IsDir() {
				if filepath.Ext(file) == ".gs" {
					info, err := entry.Info()
					if err != nil {
						errs = append(errs, fmt.Errorf("%s: %w", file, err))
					} else if info.Mode().IsRegular() {
						add(file)
					} else {
						errs = append(errs, fmt.Errorf("%s: not a regular file", file))
					}
				}
				return nil
			}
			if file != path && skipDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
		}
	}
	slices.Sort(files)
	sources := make([]source, 0, len(files))
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.PackageClauseOnly)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sources = append(sources, source{path: path, src: src, pkg: file.Name.Name})
	}
	return sources, errors.Join(errs...)
}

func skipDir(name string) bool {
	return name == "vendor" || name == "node_modules" || name == "testdata" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

func checkWorldSelectors(files []source, methods map[string]map[string]bool) error {
	allMethods := map[string]bool{}
	for _, typeMethods := range methods {
		for name := range typeMethods {
			allMethods[name] = true
		}
	}
	var errs []error
	for _, file := range files {
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, file.path, file.src, 0)
		if err != nil {
			continue
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			sel, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			parts := selectorParts(sel)
			if len(parts) == 2 && parts[0] == "world" && allMethods[parts[1]] && !methods["World"][parts[1]] {
				pos := fset.Position(sel.Sel.Pos())
				errs = append(errs, fmt.Errorf("%s: goscript: method %s is not defined on world", pos, parts[1]))
			}
			return true
		})
	}
	return errors.Join(errs...)
}

type importedSymbols struct {
	functions map[string]bool
	values    map[string]bool
}

func scriptImports(files []source) map[string]importedSymbols {
	imports := map[string]importedSymbols{}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file.path, file.src, 0)
		if err != nil {
			continue
		}
		aliases := map[string]string{}
		for _, spec := range parsed.Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			alias := path.Base(p)
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			aliases[alias] = p
			if _, ok := imports[p]; !ok {
				imports[p] = importedSymbols{functions: map[string]bool{}, values: map[string]bool{}}
			}
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			sel, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			parts := selectorParts(sel)
			if len(parts) != 2 {
				return true
			}
			p, ok := aliases[parts[0]]
			if !ok || !exported(parts[1]) {
				return true
			}
			symbols := imports[p]
			if call, ok := parentCall(parsed, sel); ok {
				if call.Fun == sel {
					symbols.functions[parts[1]] = true
				} else {
					symbols.values[parts[1]] = true
				}
			} else {
				symbols.values[parts[1]] = true
			}
			imports[p] = symbols
			return true
		})
	}
	return imports
}

func parentCall(file *ast.File, target ast.Node) (*ast.CallExpr, bool) {
	var found *ast.CallExpr
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if ok && call.Fun == target {
			found = call
			return false
		}
		return found == nil
	})
	return found, found != nil
}

func exported(name string) bool {
	first, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(first)
}

func configureImports(env *goscript.Env, files []source) []string {
	imports := scriptImports(files)
	var paths []string
	for p := range imports {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	cache := map[string]*goscript.Library{}
	env.SetImporter(func(p string) (*goscript.Library, error) {
		if lib := cache[p]; lib != nil {
			return lib, nil
		}
		symbols, ok := imports[p]
		if !ok {
			return nil, fmt.Errorf("library source is not in the checked paths")
		}
		src := stubLibrary(symbols)
		prog, err := goscript.Compile(p, src, nil)
		if err != nil {
			return nil, err
		}
		mod, err := goscript.New(goscript.Options{}).Load(prog)
		if err != nil {
			return nil, err
		}
		lib := goscript.NewLibrary(p)
		lib.Bind(mod)
		cache[p] = lib
		return lib, nil
	})
	return paths
}

func stubLibrary(symbols importedSymbols) []byte {
	var out strings.Builder
	out.WriteString("package imported\n")
	var functions, values []string
	for name := range symbols.functions {
		functions = append(functions, name)
	}
	for name := range symbols.values {
		values = append(values, name)
	}
	slices.Sort(functions)
	slices.Sort(values)
	for _, name := range functions {
		fmt.Fprintf(&out, "func %s(args ...any) any { return nil }\n", name)
	}
	for _, name := range values {
		fmt.Fprintf(&out, "var %s any\n", name)
	}
	return []byte(out.String())
}

func componentRefs(files []source) []string {
	refs := map[string]bool{}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file.path, file.src, 0)
		if err != nil {
			continue
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			sel, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			parts := selectorParts(sel)
			if len(parts) >= 2 && parts[0] == "comp" {
				refs[file.path] = true
			}
			return true
		})
	}
	var paths []string
	for path := range refs {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

func dynamicHostFields(files []source, knownRoots map[string]bool) []string {
	refs := map[string]bool{}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file.path, file.src, 0)
		if err != nil {
			continue
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			sel, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			parts := selectorParts(sel)
			if len(parts) > 1 && (!knownRoots[parts[0]] || parts[0] == "res") {
				refs[file.path] = true
			}
			return true
		})
	}
	var paths []string
	for path := range refs {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

func selectorParts(expr ast.Expr) []string {
	switch e := expr.(type) {
	case *ast.Ident:
		return []string{e.Name}
	case *ast.SelectorExpr:
		return append(selectorParts(e.X), e.Sel.Name)
	default:
		return nil
	}
}
