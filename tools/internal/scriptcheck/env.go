package scriptcheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/goscript"
)

func checkEnv(files []source) (*goscript.Env, []string, []string, map[string]bool, map[string]map[string]bool, error) {
	root, err := sourceRoot()
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	funcs, globals, types, methods, fields, err := engineSymbols(root)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	projectFuncs, projectWarnings, err := projectExports(files)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	funcs = append(funcs, projectFuncs...)
	slices.Sort(funcs)
	funcs = slices.Compact(funcs)
	roots := map[string]bool{}
	for _, name := range append(append(slices.Clone(funcs), globals...), mapKeys(types)...) {
		root, _, _ := strings.Cut(name, ".")
		roots[root] = true
	}
	for alias := range importAliases(files) {
		roots[alias] = true
	}

	dynamicFields := map[string]map[string]bool{}
	addDynamicField := func(typeName, field string) {
		if dynamicFields[typeName] == nil {
			dynamicFields[typeName] = map[string]bool{}
		}
		dynamicFields[typeName][field] = true
	}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file.path, file.src, 0)
		if err != nil {
			continue
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.SelectorExpr:
				parts := selectorParts(n)
				if len(parts) >= 2 && parts[0] == "comp" {
					componentName := strings.Join(parts[:2], ".")
					types[componentName] = true
					for i := 2; i < len(parts); i++ {
						addDynamicField(componentName, parts[i])
					}
				} else if len(parts) > 1 && parts[0] == "res" {
					for i := 1; i < len(parts); i++ {
						addDynamicField("Resources", parts[i])
					}
				} else if len(parts) > 1 && !roots[parts[0]] {
					for i := 1; i < len(parts); i++ {
						addDynamicField("Entity", parts[i])
					}
				}
			case *ast.CompositeLit:
				typeName := strings.Join(selectorParts(n.Type), ".")
				for _, elt := range n.Elts {
					if kv, ok := elt.(*ast.KeyValueExpr); ok {
						if id, ok := kv.Key.(*ast.Ident); ok {
							if strings.HasPrefix(typeName, "comp.") {
								addDynamicField(typeName, id.Name)
							} else if typeName == "" {
								addDynamicField("Entity", id.Name)
							}
						}
					}
				}
			}
			return true
		})
	}

	registered := map[string]bool{}
	addType := func(env *goscript.Env, name string) {
		if registered[name] {
			return
		}
		if !types[name] {
			return
		}
		t := &goscript.Type{
			Name:       name,
			Fields:     checkerFields(fields[name], dynamicFields[name]),
			Methods:    methodStubs(methods[name]),
			TypeSelect: func(*goscript.VM, string) (goscript.Value, error) { return goscript.Value{}, nil },
			New:        func(*goscript.Call) error { return nil },
		}
		env.Type(t)
		registered[name] = true
	}

	env := goscript.NewEnv()
	for _, name := range funcs {
		env.Func(name, func(*goscript.Call) error { return nil })
	}
	for _, name := range globals {
		switch name {
		case "world":
			t := &goscript.Type{Name: "World", Methods: methodStubs(methods["World"])}
			env.Type(t)
			registered["World"] = true
			env.Global(name, goscript.HostValue(t, new(byte)))
		case "res":
			t := &goscript.Type{Name: "Resources", Fields: checkerFields(fields["Resources"], dynamicFields["Resources"])}
			env.Type(t)
			registered["Resources"] = true
			env.Global(name, goscript.HostValue(t, new(byte)))
		default:
			if strings.Contains(name, ".") {
				env.Global(name, goscript.Value{})
			}
		}
	}
	for name := range types {
		addType(env, name)
	}

	configureImports(env, files)
	dynamic := componentRefs(files)
	return env, dynamic, projectWarnings, roots, methods, nil
}

func mapKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	return keys
}

func importAliases(files []source) map[string]bool {
	aliases := map[string]bool{}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file.path, file.src, parser.ImportsOnly)
		if err != nil {
			continue
		}
		for _, spec := range parsed.Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			alias := path.Base(p)
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			aliases[alias] = true
		}
	}
	return aliases
}

func sourceRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("locate script checker source")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	if _, err := os.Stat(filepath.Join(root, "script")); err != nil {
		return "", fmt.Errorf("locate engine script API sources: %w", err)
	}
	return root, nil
}

func engineSymbols(root string) (funcs, globals []string, types map[string]bool, methods, fields map[string]map[string]bool, err error) {
	types, methods, fields = map[string]bool{
		"Entity": true, "Vec2": true, "Color": true, "World": true,
		"Resources": true, "Query": true,
	}, map[string]map[string]bool{}, map[string]map[string]bool{}
	dir := filepath.Join(root, "script")
	var sourceFiles []*ast.File
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != dir && skipDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if parseErr != nil {
			return parseErr
		}
		sourceFiles = append(sourceFiles, f)
		ast.Inspect(f, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if ok && len(call.Args) > 0 {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Func" && isEnvIdent(sel.X) {
					if name := stringArg(call.Args[0]); name != "" {
						funcs = append(funcs, name)
					}
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Global" && isEnvIdent(sel.X) {
					if name := stringArg(call.Args[0]); name != "" {
						globals = append(globals, name)
					}
				}
				if calledName(call.Fun) == "newHandleType" && len(call.Args) > 1 {
					if name := stringArg(call.Args[0]); name != "" {
						types[name] = true
					}
				}
			}
			n, ok := node.(*ast.CompositeLit)
			if !ok || !isGoscriptType(n.Type) {
				return true
			}
			for _, elt := range n.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				switch key.Name {
				case "Name":
					if name := stringArg(kv.Value); name != "" {
						types[name] = true
					}
				case "Fields":
					if name := typeNameInLiteral(n); name != "" {
						addTypeMethodKeys(fields, name, kv.Value)
					}
				case "Methods":
					if name := typeNameInLiteral(n); name != "" {
						addTypeMethodKeys(methods, name, kv.Value)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		return nil, nil, nil, nil, nil, fmt.Errorf("read engine script API: %w", err)
	}
	collectEngineMethods(sourceFiles, methods, fields)
	globals = append(globals, stringEntries(filepath.Join(root, "script", "speech.go"), "speechKinds", "speech.")...)
	globals = append(globals, stringEntries(filepath.Join(root, "tween", "ease.go"), "easeNames", "tween.")...)

	err = filepath.WalkDir(filepath.Join(root, "script", "api"), func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if parseErr != nil {
			return parseErr
		}
		funcs = append(funcs, markedExports(f)...)
		return nil
	})
	if err != nil {
		return nil, nil, nil, nil, nil, fmt.Errorf("read engine script exports: %w", err)
	}
	slices.Sort(funcs)
	funcs = slices.Compact(funcs)
	return funcs, globals, types, methods, fields, nil
}

func collectEngineMethods(files []*ast.File, methods, fields map[string]map[string]bool) {
	typeNames := map[string]string{}
	methodOwners := map[string]string{}
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				values, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range values.Names {
					if i < len(values.Values) {
						if typeName := typeNameInExpr(values.Values[i]); typeName != "" {
							typeNames[name.Name] = typeName
						}
					}
				}
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			assign, ok := node.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for i, lhs := range assign.Lhs {
				if i < len(assign.Rhs) {
					if typeName := typeNameInExpr(assign.Rhs[i]); typeName != "" {
						typeNames[expressionName(lhs)] = typeName
					}
				}
			}
			return true
		})
	}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			assign, ok := node.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for i, lhs := range assign.Lhs {
				sel, ok := lhs.(*ast.SelectorExpr)
				if !ok || i >= len(assign.Rhs) {
					continue
				}
				switch sel.Sel.Name {
				case "Fields":
					if owner := typeNames[expressionName(sel.X)]; owner != "" {
						addTypeMethodKeys(fields, owner, assign.Rhs[i])
					}
				case "Methods":
					owner := typeNames[expressionName(sel.X)]
					if owner == "" {
						continue
					}
					if call, ok := assign.Rhs[i].(*ast.CallExpr); ok {
						methodOwners[calledName(call.Fun)] = owner
					} else {
						addTypeMethodKeys(methods, owner, assign.Rhs[i])
					}
				}
			}
			return true
		})
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if owner := methodOwners[fn.Name.Name]; owner != "" {
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					if literal, ok := node.(*ast.CompositeLit); ok {
						addTypeMethodKeys(methods, owner, literal)
					}
					return true
				})
			}
		}
	}
}

func typeNameInExpr(expr ast.Expr) string {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		expr = unary.X
	}
	literal, ok := expr.(*ast.CompositeLit)
	if !ok || !isGoscriptType(literal.Type) {
		return ""
	}
	return typeNameInLiteral(literal)
}

func typeNameInLiteral(literal *ast.CompositeLit) string {
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := pair.Key.(*ast.Ident)
		if ok && key.Name == "Name" {
			return stringArg(pair.Value)
		}
	}
	return ""
}

func expressionName(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.SelectorExpr:
		return expressionName(expr.X) + "." + expr.Sel.Name
	default:
		return ""
	}
}

func addTypeMethodKeys(methods map[string]map[string]bool, typeName string, expr ast.Expr) {
	if methods[typeName] == nil {
		methods[typeName] = map[string]bool{}
	}
	addStringKeys(methods[typeName], expr)
}

func checkerFields(staticFields, dynamicFields map[string]bool) map[string]goscript.Field {
	fields := make(map[string]goscript.Field, len(staticFields)+len(dynamicFields))
	for name := range staticFields {
		fields[name] = goscript.Field{}
	}
	for name := range dynamicFields {
		fields[name] = goscript.Field{}
	}
	return fields
}

func methodStubs(methods map[string]bool) map[string]func(*goscript.Call) error {
	stubs := make(map[string]func(*goscript.Call) error, len(methods))
	for name := range methods {
		stubs[name] = func(*goscript.Call) error { return nil }
	}
	return stubs
}

func stringEntries(path, variable, prefix string) []string {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || value.Names[0].Name != variable || len(value.Values) != 1 {
				continue
			}
			literal, ok := value.Values[0].(*ast.CompositeLit)
			if !ok {
				return nil
			}
			var entries []string
			for _, element := range literal.Elts {
				if pair, ok := element.(*ast.KeyValueExpr); ok {
					key, ok := pair.Key.(*ast.Ident)
					if !ok || key.Name != "name" {
						continue
					}
					element = pair.Value
				}
				if name := stringArg(element); name != "" {
					entries = append(entries, prefix+name)
				}
			}
			return entries
		}
	}
	return nil
}

func projectExports(files []source) ([]string, []string, error) {
	var funcs []string
	var warnings []string
	root, err := os.Getwd()
	if err != nil {
		return nil, nil, err
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && skipDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: warning: project Go source could not be parsed; script exports there could not be discovered", path))
			return nil
		}
		funcs = append(funcs, markedExports(f)...)
		if hasCustomEnv(f) {
			warnings = append(warnings, fmt.Sprintf("%s: warning: script.Config.Env can register APIs at run time; those APIs could not be verified", path))
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read project script exports: %w", err)
	}
	slices.Sort(warnings)
	return funcs, slices.Compact(warnings), nil
}

func hasCustomEnv(file *ast.File) bool {
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		switch typ := literal.Type.(type) {
		case *ast.Ident:
			if typ.Name != "Config" {
				return true
			}
		case *ast.SelectorExpr:
			if typ.Sel.Name != "Config" {
				return true
			}
		default:
			return true
		}
		for _, elt := range literal.Elts {
			if pair, ok := elt.(*ast.KeyValueExpr); ok {
				if key, ok := pair.Key.(*ast.Ident); ok && key.Name == "Env" {
					found = true
					return false
				}
			}
		}
		return !found
	})
	return found
}

func markedExports(file *ast.File) []string {
	var funcs []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Doc == nil {
			continue
		}
		namespace, name := file.Name.Name, fn.Name.Name
		marked := false
		for _, comment := range fn.Doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(comment.Text, "//"), "/*"))
			if !strings.HasPrefix(text, "+script:export") {
				continue
			}
			marked = true
			_, fields, _ := strings.Cut(text, ":")
			if strings.HasPrefix(fields, "export:") {
				fields = strings.TrimPrefix(fields, "export:")
				for _, field := range strings.Split(fields, ",") {
					key, value, ok := strings.Cut(strings.TrimSpace(field), "=")
					if !ok {
						continue
					}
					switch strings.TrimSpace(key) {
					case "ns":
						namespace = strings.TrimSpace(value)
					case "name":
						name = strings.TrimSpace(value)
					}
				}
			}
		}
		if marked && token.IsIdentifier(namespace) && token.IsIdentifier(name) {
			funcs = append(funcs, namespace+"."+name)
		}
	}
	return funcs
}

func isGoscriptType(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Type" && isGoscriptIdent(sel.X)
}

func isGoscriptIdent(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "goscript"
}

func isEnvIdent(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "env"
}

func calledName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.IndexExpr:
		return calledName(e.X)
	case *ast.IndexListExpr:
		return calledName(e.X)
	case *ast.SelectorExpr:
		return e.Sel.Name
	default:
		return ""
	}
}

func stringArg(expr ast.Expr) string {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	value, _ := strconv.Unquote(lit.Value)
	return value
}

func addStringKeys(dst map[string]bool, expr ast.Expr) {
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key := stringArg(kv.Key); key != "" {
			dst[key] = true
		}
	}
}
