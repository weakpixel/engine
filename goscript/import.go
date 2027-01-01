package goscript

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// Library is a script library as its importers see it: a stable handle for
// an import path, bound to the [Module] that currently implements it.
//
// The host creates one Library per path and returns it from its
// [Importer]. A script that imports the library compiles against the
// exports of the bound Module's [Program]: its exported functions, vars
// and constants. At run time, a reference such as combat.Damage reads the
// bound Module's global through a slot of the importing Module; when the
// host binds a new Module (a reload), each slot finds its name again on
// first use, so importers keep working without recompiling. Constants are
// folded into the importer when it compiles: a reload that changes an
// exported constant needs the importers recompiled ([Program.SameConsts]).
//
// Bind and Module may be called from any goroutine. The bound Module is
// used from its VM's goroutine like any other Module: load the library
// into the VM that runs its importers.
type Library struct {
	path  string
	bound atomic.Pointer[Module]
}

// NewLibrary returns an unbound library for the import path p.
func NewLibrary(p string) *Library { return &Library{path: p} }

// Path returns the import path given to [NewLibrary].
func (l *Library) Path() string { return l.path }

// Bind makes m the library's implementation; nil unbinds it, after which
// importers fail with a runtime error when they reach the library.
func (l *Library) Bind(m *Module) { l.bound.Store(m) }

// Module returns the bound Module, or nil.
func (l *Library) Module() *Module { return l.bound.Load() }

// Importer returns the library for an import path, or an error that the
// compiler reports at the import ("could not import "p": err"). Set it with
// [Env.SetImporter].
type Importer func(path string) (*Library, error)

// SetImporter makes imp resolve the import declarations of scripts compiled
// against e. Without an importer a script cannot import anything. The
// compiler calls imp while it holds e's read lock, so imp must not add
// names to e or compile against it: load a script's libraries first
// ([ImportPaths]) and let imp only look them up. imp may be called from
// several compiles at once.
func (e *Env) SetImporter(imp Importer) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.importer = imp
}

// isLibraryPath reports whether an import path names a script library: a
// library lives in a folder of an asset package, so its path has a slash
// ("global/lib/combat"). A path without one names a host namespace
// (import eb "ebiten").
func isLibraryPath(p string) bool { return strings.Contains(p, "/") }

// ImportPaths returns the library import paths of a script in source order,
// reading only its package clause and imports, so a host can load a
// script's libraries before compiling it; imports of host namespaces are
// not libraries and are left out. name is used in error positions.
func ImportPaths(name string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(f.Imports))
	for _, spec := range f.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err == nil && isLibraryPath(p) {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// Imports returns the import paths of the script, in source order.
func (p *Program) Imports() []string { return p.importPaths }

// SameConsts reports whether p and q export the same constants with the
// same values. When a library is reloaded and its constants changed, the
// scripts that import it must be recompiled, because they folded the old
// values.
func (p *Program) SameConsts(q *Program) bool {
	if len(p.consts) != len(q.consts) {
		return false
	}
	for name, v := range p.consts {
		w, ok := q.consts[name]
		if !ok || v.Kind() != w.Kind() || !constant.Compare(v, token.EQL, w) {
			return false
		}
	}
	return true
}

// importRef is one imported function or var a program uses, by name: the
// operand of opGetImport and opSetImport.
type importRef struct {
	lib    *Library
	name   string
	qual   string // as written: "combat.Damage"
	isFunc bool
}

// importSlot caches where an importRef was found: global g of mod. It is
// valid while mod is still the library's bound Module.
type importSlot struct {
	mod *Module
	g   int
}

// importGlobal returns the Module and global index of import reference ref
// of m, finding the name again when the library was rebound since the last
// use. The common case is one atomic load and a compare, with no
// allocation; msg is a runtime error message.
func (m *Module) importGlobal(ref int) (lib *Module, g int, msg string) {
	r := &m.prog.importRefs[ref]
	s := &m.imports[ref]
	lib = r.lib.bound.Load()
	if lib == s.mod && lib != nil {
		return lib, s.g, ""
	}
	if lib == nil {
		return nil, 0, "library " + strconv.Quote(r.lib.path) + " is not loaded"
	}
	g, ok := lib.prog.byName[r.name]
	switch {
	case !ok:
		return nil, 0, r.qual + " no longer exists"
	case (lib.prog.funcs[g] != nil) != r.isFunc && r.isFunc:
		return nil, 0, r.qual + " is no longer a function"
	case (lib.prog.funcs[g] != nil) != r.isFunc:
		return nil, 0, r.qual + " is no longer a variable"
	}
	s.mod, s.g = lib, g
	return lib, g, ""
}

// pkgImport is one import declaration of the script being compiled.
type pkgImport struct {
	name string
	path string
	pos  token.Pos // in the last file that has the import
	lib  *Library
	prog *Program // the library's program when the script compiled
	used bool
	// members are the names already resolved: an import ref or a const.
	members map[string]*symbol
}

// collectImports resolves the script's import declarations with the env's
// importer and declares each import name in the module scope.
func (c *compiler) collectImports(file *ast.File) {
	for _, spec := range file.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			c.d.errorf(spec.Path.Pos(), "invalid import path %s", spec.Path.Value)
			continue
		}
		pos, name := spec.Path.Pos(), path.Base(p)
		if spec.Name != nil {
			pos, name = spec.Name.Pos(), spec.Name.Name
		}
		if !token.IsIdentifier(name) {
			c.d.errorf(pos, "import %q has no valid name: give it one (import name %q)", p, p)
			continue
		}
		if !isLibraryPath(p) && c.env != nil && c.env.namespaces[p] {
			c.collectNamespaceImport(spec, p, name, pos)
			continue
		}
		if !slices.Contains(c.prog.importPaths, p) { // files of a library may import the same one
			c.prog.importPaths = append(c.prog.importPaths, p)
		}
		if c.env != nil && c.env.taken(name) {
			c.d.errorf(pos, "import name %s is a host name: give the import another name (import my%s %q)", name, upperFirst(name), p)
			continue
		}
		if sym, dup := c.module.names[name]; dup {
			if !c.sameImport(sym, p, pos) {
				c.d.errorf(pos, "%s redeclared in this block", name)
			}
			continue
		}
		var lib *Library
		if c.env != nil && c.env.importer != nil {
			lib, err = c.env.importer(p)
		} else {
			err = errNoImporter
		}
		if err == nil && (lib == nil || lib.Module() == nil) {
			err = errNotLoaded
		}
		if err != nil {
			c.d.errorf(spec.Path.Pos(), "could not import %q: %v", p, err)
			continue
		}
		imp := &pkgImport{name: name, path: p, pos: spec.Path.Pos(), lib: lib, prog: lib.Module().prog, members: map[string]*symbol{}}
		c.imports = append(c.imports, imp)
		c.module.names[name] = &symbol{kind: symPackage, pkg: imp}
	}
}

// sameImport reports whether the import at pos, whose name is taken by sym,
// is the import of path p again in another file of the program. Each file of a
// library lists what it uses, as in Go; they share the one name.
func (c *compiler) sameImport(sym *symbol, p string, pos token.Pos) bool {
	imp := sym.pkg
	if imp == nil || imp.path != p || c.d.fset.File(imp.pos) == c.d.fset.File(pos) {
		return false
	}
	imp.pos = pos
	return true
}

// collectNamespaceImport declares name for the host namespace p: import eb
// "ebiten" lets the script write eb.Name for ebiten.Name. The namespaces
// stay predeclared, so the import is optional, but once written it must be
// used, as for a library. The name may be the namespace's own.
func (c *compiler) collectNamespaceImport(spec *ast.ImportSpec, p, name string, pos token.Pos) {
	if name != p && c.env.taken(name) {
		c.d.errorf(pos, "import name %s is a host name: give the import another name (import my%s %q)", name, upperFirst(name), p)
		return
	}
	if sym, dup := c.module.names[name]; dup {
		if !c.sameImport(sym, p, pos) {
			c.d.errorf(pos, "%s redeclared in this block", name)
		}
		return
	}
	imp := &pkgImport{name: name, path: p, pos: spec.Path.Pos()}
	c.imports = append(c.imports, imp)
	c.module.names[name] = &symbol{kind: symNamespace, pkg: imp, ns: p}
}

// checkImportsUsed reports imports the script never uses, as Go does.
func (c *compiler) checkImportsUsed() {
	for _, imp := range c.imports {
		if !imp.used {
			c.d.errorf(imp.pos, "%q imported and not used", imp.path)
		}
	}
}

// collectExports records the script's exported constants with their
// values, for the scripts that import it.
func (c *compiler) collectExports() {
	for name, sym := range c.module.names {
		if sym.kind != symConst || !token.IsExported(name) || sym.value == nil || sym.value.Kind() == constant.Unknown {
			continue
		}
		if c.prog.consts == nil {
			c.prog.consts = map[string]constant.Value{}
		}
		c.prog.consts[name] = sym.value
	}
}

// importMember resolves pkg.Name: a constant becomes a folded symConst, a
// function or var an import ref (symImport). It reports an error, and
// returns nil, for a name the library does not export.
func (c *compiler) importMember(imp *pkgImport, sel *ast.Ident) *symbol {
	imp.used = true
	name := sel.Name
	if sym, ok := imp.members[name]; ok {
		return sym
	}
	if !token.IsExported(name) {
		c.d.errorf(sel.Pos(), "name %s not exported by package %s", name, imp.name)
		return nil
	}
	p := imp.prog
	var sym *symbol
	if v, ok := p.consts[name]; ok {
		sym = &symbol{kind: symConst, value: v}
	} else if g, ok := p.byName[name]; ok {
		ref := len(c.prog.importRefs)
		if ref > maxBx {
			c.d.errorf(sel.Pos(), "script uses more than %d imported names", maxBx+1)
			return nil
		}
		isFunc := p.funcs[g] != nil
		c.prog.importRefs = append(c.prog.importRefs, importRef{lib: imp.lib, name: name, qual: imp.name + "." + name, isFunc: isFunc})
		sym = &symbol{kind: symImport, global: ref, isFunc: isFunc}
	} else {
		c.importType(imp, sel)
		return nil
	}
	imp.members[name] = sym
	return sym
}

// importType reports pkg.Name used as a type: library types are private
// to the library for now.
func (c *compiler) importType(imp *pkgImport, sel *ast.Ident) {
	imp.used = true
	for _, st := range imp.prog.structs {
		if st.name == sel.Name {
			c.d.errorf(sel.Pos(), "%s.%s is a type: types of a library cannot be used outside it yet", imp.name, sel.Name)
			return
		}
	}
	c.d.errorf(sel.Pos(), "undefined: %s.%s", imp.name, sel.Name)
}

// importSel resolves sel when it is pkg.Name for an import pkg that no
// local name shadows: the member's symbol (nil after an error) and true.
func (fs *funcState) importSel(sel *ast.SelectorExpr) (*symbol, bool) {
	imp := fs.importOf(sel.X)
	if imp == nil {
		return nil, false
	}
	return fs.c.importMember(imp, sel.Sel), true
}

// importOf returns the import x names, or nil.
func (fs *funcState) importOf(x ast.Expr) *pkgImport {
	id, ok := x.(*ast.Ident)
	if !ok {
		return nil
	}
	if sym := fs.lookup(id.Name); sym != nil && sym.kind == symPackage {
		return sym.pkg
	}
	return nil
}

// importConst returns the value of pkg.Name when it is an exported
// constant of an import, for the constant folder. It reports no errors:
// anything else is compiled, and reported, as an expression.
func importConst(sel *ast.SelectorExpr, sc *scope) (constant.Value, bool) {
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil, false
	}
	sym := sc.lookup(id.Name)
	if sym == nil || sym.kind != symPackage {
		return nil, false
	}
	v, ok := sym.pkg.prog.consts[sel.Sel.Name]
	if ok && token.IsExported(sel.Sel.Name) {
		sym.pkg.used = true
		return v, true
	}
	return nil, false
}

// upperFirst returns s with its first letter upper case, for the alias a
// message suggests.
func upperFirst(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}

// errNoImporter and errNotLoaded are the reasons an import fails without
// the importer's own error.
var (
	errNoImporter = importError("the host provides no script libraries")
	errNotLoaded  = importError("library is not loaded")
)

type importError string

func (e importError) Error() string { return string(e) }
