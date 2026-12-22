package script

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"strings"
	"testing"

	"github.com/weakpixel/engine/goscript"
)

// ebitenDecls returns every top-level name the packages in the Ebiten
// module's root and inpututil declare, and the ones whose doc comment has a
// "Deprecated:" paragraph. In a const or var group the paragraph on one spec
// covers the specs after it that have no comment of their own, the way
// Ebiten marks its old key names.
func ebitenDecls(t *testing.T) (all, deprecated map[string]bool) {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/hajimehoshi/ebiten/v2").Output()
	if err != nil {
		t.Skipf("cannot find the Ebiten sources: %v", err)
	}
	root := strings.TrimSpace(string(out))
	all, deprecated = map[string]bool{}, map[string]bool{}
	isDeprecated := func(doc *ast.CommentGroup) bool {
		if doc == nil {
			return false
		}
		for line := range strings.SplitSeq(doc.Text(), "\n") {
			if strings.HasPrefix(line, "Deprecated:") {
				return true
			}
		}
		return false
	}
	for _, dir := range []string{root, root + "/inpututil"} {
		fset := token.NewFileSet()
		pkgs, err := parser.ParseDir(fset, dir, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for name, pkg := range pkgs {
			if strings.HasSuffix(name, "_test") {
				continue
			}
			for _, f := range pkg.Files {
				for _, decl := range f.Decls {
					switch d := decl.(type) {
					case *ast.FuncDecl:
						if d.Recv == nil {
							all[d.Name.Name] = true
							if isDeprecated(d.Doc) {
								deprecated[d.Name.Name] = true
							}
						}
					case *ast.GenDecl:
						inDeprecated := false
						for _, spec := range d.Specs {
							var names []*ast.Ident
							var doc *ast.CommentGroup
							switch s := spec.(type) {
							case *ast.ValueSpec:
								names, doc = s.Names, s.Doc
							case *ast.TypeSpec:
								names, doc = []*ast.Ident{s.Name}, s.Doc
								if doc == nil && len(d.Specs) == 1 {
									doc = d.Doc
								}
							}
							switch {
							case isDeprecated(doc):
								inDeprecated = true
							case doc != nil:
								inDeprecated = false
							}
							for _, n := range names {
								all[n.Name] = true
								if inDeprecated {
									deprecated[n.Name] = true
								}
							}
						}
					}
				}
			}
		}
	}
	return all, deprecated
}

// ebitenScriptNames returns the names the ebiten namespace registers,
// without the "ebiten." prefix.
func ebitenScriptNames() []string {
	var names []string
	for _, s := range windowSetters {
		names = append(names, s.name)
	}
	names = append(names, EbitenRuntimeFuncs()...)
	addEbitenConsts(goscript.NewEnv(), nil)
	for _, e := range []*enum{keyEnum, mouseEnum, padEnum, axisEnum, cursorEnum, shapeEnum, resizingEnum} {
		names = append(names, strings.TrimPrefix(e.t.Name, "ebiten."))
		for _, n := range e.names {
			names = append(names, strings.TrimPrefix(n, "ebiten."))
		}
	}
	names = append(names, strings.TrimPrefix(monitorType.Name, "ebiten."))
	return names
}

// ebitenOnly are the names of the namespace that Ebiten does not have.
var ebitenOnly = map[string]bool{
	"Quit": true, // Ebiten ends a game by returning ebiten.Termination from Update
	// The either-side keys are Ebiten's KeyAlt, KeyControl, KeyShift and KeyMeta.
}

// TestEbitenNamespaceHasNoDeprecatedAPI checks that every name of the ebiten
// namespace is an Ebiten (or inpututil) name that Ebiten does not mark
// Deprecated. An Ebiten upgrade that deprecates something scripts use fails
// here.
func TestEbitenNamespaceHasNoDeprecatedAPI(t *testing.T) {
	all, deprecated := ebitenDecls(t)
	if !deprecated["CurrentFPS"] || !deprecated["Key0"] || !deprecated["PressedKeys"] {
		t.Fatalf("the deprecation scan missed known deprecated names: found %d", len(deprecated))
	}
	names := ebitenScriptNames()
	if len(names) < 200 {
		t.Fatalf("only %d names collected", len(names))
	}
	for _, n := range names {
		switch {
		case ebitenOnly[n]:
		case !all[n]:
			t.Errorf("ebiten.%s is not an Ebiten name", n)
		case deprecated[n]:
			t.Errorf("ebiten.%s is deprecated in Ebiten: scripts must not offer deprecated API", n)
		}
	}
}
