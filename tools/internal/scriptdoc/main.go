// Command scriptdoc generates the checked-in goscript user API reference.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/doc/comment"
	"go/parser"
	"go/printer"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const scriptExportMarker = "+script:export"

type scriptFunction struct {
	namespace string
	name      string
	doc       string
	signature string
}

type builtin struct {
	name      string
	signature string
	doc       string
}

type collection struct {
	name string
	doc  string
	gs   string
}

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "scriptdoc:", err)
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	var output string
	fs := flag.NewFlagSet("scriptdoc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&output, "o", "", "output Markdown file")
	fs.StringVar(&output, "output", "", "output Markdown file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("scriptdoc takes no positional arguments")
	}
	if output == "" {
		return errors.New("scriptdoc: -o is required")
	}

	data, err := Generate(".", "../runtime/script/api")
	if err != nil {
		return err
	}
	return writeNoop(output, data)
}

// Generate renders the functions exported to scripts from apiDir and the
// built-ins and collection documentation declared in goscriptDir.
func Generate(goscriptDir, apiDir string) ([]byte, error) {
	functions, err := collectScriptFunctions(apiDir)
	if err != nil {
		return nil, err
	}
	builtins, err := collectBuiltins(goscriptDir)
	if err != nil {
		return nil, err
	}
	collections, err := collectCollections(goscriptDir)
	if err != nil {
		return nil, err
	}
	return render(functions, builtins, collections), nil
}

func collectScriptFunctions(dir string) ([]scriptFunction, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(info os.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse script API sources in %s: %w", dir, err)
	}
	pkg := pkgs["api"]
	if pkg == nil {
		return nil, fmt.Errorf("parse script API sources in %s: package api not found", dir)
	}
	names := make([]string, 0, len(pkg.Files))
	for name := range pkg.Files {
		names = append(names, name)
	}
	slices.Sort(names)

	var functions []scriptFunction
	seen := map[string]bool{}
	for _, fileName := range names {
		file := pkg.Files[fileName]
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Doc == nil {
				continue
			}
			namespace, name, marked, err := parseExportMarker(fn.Doc, pkg.Name, fn.Name.Name)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", fset.Position(fn.Pos()), err)
			}
			if !marked {
				continue
			}
			if fn.Recv != nil {
				return nil, fmt.Errorf("%s: %s is marked for script export but is a method", fset.Position(fn.Pos()), fn.Name.Name)
			}
			fullName := namespace + "." + name
			if seen[fullName] {
				return nil, fmt.Errorf("%s: duplicate script export %s", fset.Position(fn.Pos()), fullName)
			}
			seen[fullName] = true
			signature, err := scriptSignature(namespace, name, fn.Type)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", fset.Position(fn.Pos()), fullName, err)
			}
			functions = append(functions, scriptFunction{
				namespace: namespace,
				name:      name,
				doc:       scriptFacingDoc(stripExportMarker(fn.Doc), fn.Name.Name, fullName),
				signature: signature,
			})
		}
	}
	slices.SortFunc(functions, func(a, b scriptFunction) int {
		if c := strings.Compare(a.namespace, b.namespace); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	return functions, nil
}

func scriptFacingDoc(text, goName, scriptName string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, goName) && (len(text) == len(goName) || !isIdentifierByte(text[len(goName)])) {
		return scriptName + text[len(goName):]
	}
	return text
}

func isIdentifierByte(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func parseExportMarker(doc *ast.CommentGroup, defaultNamespace, goName string) (namespace, name string, marked bool, err error) {
	namespace, name = defaultNamespace, goName
	for _, line := range doc.List {
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line.Text, "//"), "/*"))
		if !strings.HasPrefix(text, scriptExportMarker) {
			continue
		}
		if marked {
			return "", "", false, fmt.Errorf("duplicate %s marker", scriptExportMarker)
		}
		marked = true
		rest := strings.TrimSpace(strings.TrimPrefix(text, scriptExportMarker))
		if rest == "" {
			continue
		}
		if !strings.HasPrefix(rest, ":") {
			return "", "", false, fmt.Errorf("invalid %s marker", scriptExportMarker)
		}
		for _, field := range strings.Split(strings.TrimPrefix(rest, ":"), ",") {
			key, value, ok := strings.Cut(strings.TrimSpace(field), "=")
			if !ok || value == "" {
				return "", "", false, fmt.Errorf("invalid %s field %q", scriptExportMarker, field)
			}
			switch strings.TrimSpace(key) {
			case "ns":
				namespace = strings.TrimSpace(value)
			case "name":
				name = strings.TrimSpace(value)
			default:
				return "", "", false, fmt.Errorf("unknown %s field %q", scriptExportMarker, key)
			}
		}
	}
	if marked && (!token.IsIdentifier(namespace) || !token.IsIdentifier(name)) {
		return "", "", false, fmt.Errorf("invalid script export name %q", namespace+"."+name)
	}
	return namespace, name, marked, nil
}

func stripExportMarker(doc *ast.CommentGroup) string {
	var lines []string
	for _, line := range doc.List {
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line.Text, "//"), "/*"))
		if strings.HasPrefix(text, scriptExportMarker) {
			continue
		}
		lines = append(lines, line.Text)
	}
	return (&ast.CommentGroup{List: comments(lines)}).Text()
}

func comments(lines []string) []*ast.Comment {
	out := make([]*ast.Comment, 0, len(lines))
	for _, line := range lines {
		out = append(out, &ast.Comment{Text: line})
	}
	return out
}

func scriptSignature(namespace, name string, typ *ast.FuncType) (string, error) {
	var params []string
	paramIndex := 0
	if typ.Params != nil {
		for _, field := range typ.Params.List {
			if isInjectedContext(field.Type) {
				continue
			}
			typeName, err := scriptType(field.Type)
			if err != nil {
				return "", err
			}
			if ellipsis, ok := field.Type.(*ast.Ellipsis); ok {
				typeName, err = scriptType(ellipsis.Elt)
				if err != nil {
					return "", err
				}
				typeName = "..." + typeName
			}
			fieldNames := field.Names
			if len(fieldNames) == 0 {
				paramIndex++
				params = append(params, fmt.Sprintf("arg%d %s", paramIndex, typeName))
				continue
			}
			for _, fieldName := range fieldNames {
				paramIndex++
				param := fieldName.Name
				if param == "_" {
					param = fmt.Sprintf("arg%d", paramIndex)
				}
				params = append(params, param+" "+typeName)
			}
		}
	}

	results, err := scriptResults(typ.Results)
	if err != nil {
		return "", err
	}
	signature := namespace + "." + name + "(" + strings.Join(params, ", ") + ")"
	switch len(results) {
	case 0:
	case 1:
		signature += " " + results[0]
	default:
		signature += " (" + strings.Join(results, ", ") + ")"
	}
	return signature, nil
}

func scriptResults(fields *ast.FieldList) ([]string, error) {
	if fields == nil {
		return nil, nil
	}
	var results []string
	for i, field := range fields.List {
		if i == len(fields.List)-1 && isErrorType(field.Type) {
			continue
		}
		name, err := scriptType(field.Type)
		if err != nil {
			return nil, err
		}
		count := max(1, len(field.Names))
		for range count {
			results = append(results, name)
		}
	}
	return results, nil
}

func scriptType(expr ast.Expr) (string, error) {
	switch typ := expr.(type) {
	case *ast.Ident:
		switch typ.Name {
		case "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr":
			return "int", nil
		case "float32", "float64":
			return "float", nil
		default:
			return typ.Name, nil
		}
	case *ast.SelectorExpr:
		name := typ.Sel.Name
		switch name {
		case "Vec2":
			return "Vec2", nil
		case "Color":
			return "Color", nil
		case "Entity":
			return "Entity", nil
		case "Categories":
			return "int", nil
		}
		if strings.HasSuffix(name, "Handle") {
			return strings.TrimSuffix(name, "Handle"), nil
		}
		return name, nil
	case *ast.Ellipsis:
		elem, err := scriptType(typ.Elt)
		return "..." + elem, err
	case *ast.StarExpr:
		if isInjectedContext(typ) {
			return "", fmt.Errorf("injected game.Context cannot be rendered as a script parameter")
		}
		return scriptType(typ.X)
	case *ast.ArrayType:
		return "list", nil
	default:
		var b bytes.Buffer
		if err := printer.Fprint(&b, token.NewFileSet(), expr); err != nil {
			return "", fmt.Errorf("format Go type: %w", err)
		}
		return "", fmt.Errorf("unsupported script API type %s", b.String())
	}
}

func isInjectedContext(expr ast.Expr) bool {
	ptr, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := ptr.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Context" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "game"
}

func isErrorType(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "error"
}

func collectBuiltins(dir string) ([]builtin, error) {
	path := filepath.Join(dir, "builtin.go")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse goscript built-ins %s: %w", path, err)
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || value.Names[0].Name != "builtinSpecs" || len(value.Values) != 1 {
				continue
			}
			literal, ok := value.Values[0].(*ast.CompositeLit)
			if !ok {
				return nil, fmt.Errorf("%s: builtinSpecs must be a composite literal", path)
			}
			var builtins []builtin
			for _, elt := range literal.Elts {
				item, ok := elt.(*ast.CompositeLit)
				if !ok || len(item.Elts) != 3 {
					return nil, fmt.Errorf("%s: malformed builtinSpecs entry", path)
				}
				fields := [3]string{}
				for i, elt := range item.Elts {
					basic, ok := elt.(*ast.BasicLit)
					if !ok || basic.Kind != token.STRING {
						return nil, fmt.Errorf("%s: builtinSpecs fields must be string literals", path)
					}
					fields[i], err = strconv.Unquote(basic.Value)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", path, err)
					}
				}
				builtins = append(builtins, builtin{name: fields[0], signature: fields[1], doc: fields[2]})
			}
			return builtins, nil
		}
	}
	return nil, fmt.Errorf("%s: builtinSpecs declaration not found", path)
}

func collectCollections(dir string) ([]collection, error) {
	path := filepath.Join(dir, "builtin.go")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse goscript collection docs %s: %w", path, err)
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || value.Names[0].Name != "collectionSpecs" || len(value.Values) != 1 {
				continue
			}
			literal, ok := value.Values[0].(*ast.CompositeLit)
			if !ok {
				return nil, fmt.Errorf("%s: collectionSpecs must be a composite literal", path)
			}
			var collections []collection
			for _, elt := range literal.Elts {
				item, ok := elt.(*ast.CompositeLit)
				if !ok || len(item.Elts) != 3 {
					return nil, fmt.Errorf("%s: malformed collectionSpecs entry", path)
				}
				fields := [3]string{}
				for i, elt := range item.Elts {
					basic, ok := elt.(*ast.BasicLit)
					if !ok || basic.Kind != token.STRING {
						return nil, fmt.Errorf("%s: collectionSpecs fields must be string literals", path)
					}
					fields[i], err = strconv.Unquote(basic.Value)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", path, err)
					}
				}
				collections = append(collections, collection{name: fields[0], doc: fields[1], gs: fields[2]})
			}
			return collections, nil
		}
	}
	return nil, fmt.Errorf("%s: collectionSpecs declaration not found", path)
}

func render(functions []scriptFunction, builtins []builtin, collections []collection) []byte {
	var out bytes.Buffer
	out.WriteString("# Goscript API reference\n\n")
	out.WriteString("> Generated from goscript built-ins and script API source. Do not edit this page directly. Update the source and run `go generate ./goscript` to regenerate it.\n\n")
	out.WriteString("This page lists built-in functions, the `list` and `dict` collection forms, and engine namespace calls available to `.gs` scripts.\n\n")
	out.WriteString("The `number` label means either `int` or `float`; it is not a script type. Other runtime APIs, including `world`, `res`, `comp`, `input`, `log`, `tween`, `vec2`, `rgba`, the methods of `Vec2` and `Rect`, and collision queries, are documented in the [scripting guide](scripting.md). The language syntax and value rules are described in the [goscript design reference](../../design/goscript.md#the-language).\n\n")

	if len(builtins) > 0 {
		out.WriteString("## Built-in functions\n\n")
		for _, item := range builtins {
			fmt.Fprintf(&out, "### `%s`\n\n", item.name)
			writeComment(&out, item.doc)
			fmt.Fprintf(&out, "```text\n%s\n```\n\n", item.signature)
		}
	}
	for _, item := range collections {
		fmt.Fprintf(&out, "## %s\n\n", item.name)
		out.WriteString(item.doc)
		out.WriteString("\n\n")
		out.WriteString("```goscript\n")
		out.WriteString(item.gs)
		out.WriteString("\n```\n\n")
	}

	namespace := ""
	for _, fn := range functions {
		if fn.namespace != namespace {
			namespace = fn.namespace
			fmt.Fprintf(&out, "## `%s` namespace\n\n", namespace)
		}
		fmt.Fprintf(&out, "### `%s.%s`\n\n", fn.namespace, fn.name)
		writeComment(&out, fn.doc)
		fmt.Fprintf(&out, "```text\n%s\n```\n\n", fn.signature)
	}
	return out.Bytes()
}

func writeComment(out *bytes.Buffer, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	data := (&comment.Printer{}).Markdown((&comment.Parser{}).Parse(text))
	out.Write(data)
	if !bytes.HasSuffix(data, []byte("\n")) {
		out.WriteByte('\n')
	}
	out.WriteByte('\n')
}

func writeNoop(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", dir, err)
	}
	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read existing output %s: %w", path, err)
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary output: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write output %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close output %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace output %s: %w", path, err)
	}
	cleanup = false
	return nil
}
