package gen

import (
	"fmt"
	"go/format"
	"go/types"
	"path"
	"slices"
	"strings"
)

// renderScript produces zz__script.go for the exports of package pkg, or
// nil when there are none. Each export gets a glue function
// script_<ns>_<Name> that unpacks the script's arguments with a bind.Args,
// calls the Go function and packs its results; init registers them all
// with bind.Register.
func renderScript(pkg *types.Package, exports []export) ([]byte, error) {
	if len(exports) == 0 {
		return nil, nil
	}
	exports = slices.Clone(exports)
	slices.SortFunc(exports, func(a, b export) int { return strings.Compare(a.script, b.script) })

	al := newAliases(pkg.Path())
	al.used = map[string]bool{"bind": true, "goscript": true, "reflect": true}
	typeString := func(t types.Type) string { return types.TypeString(t, al.qualify) }

	var funcs, regs strings.Builder
	for _, ex := range exports {
		glue := "script_" + strings.ReplaceAll(ex.script, ".", "_")
		renderGlue(&funcs, ex, glue, typeString)
		renderRegistration(&regs, ex, glue, typeString)
	}

	var b strings.Builder
	b.WriteString(generatedHeader + "\n\n")
	fmt.Fprintf(&b, "package %s\n\n", pkg.Name())
	b.WriteString("import (\n")
	// The standard library first, then the modules, as goimports groups
	// them.
	var std, mods []string
	if strings.Contains(regs.String(), "reflect.") {
		std = append(std, `"reflect"`)
	}
	mods = append(mods, `"github.com/weakpixel/engine/goscript"`, `"github.com/weakpixel/engine/runtime/script/bind"`)
	for _, imp := range al.order {
		spec := fmt.Sprintf("%q", imp.Path)
		if path.Base(imp.Path) != imp.Name {
			spec = imp.Name + " " + spec
		}
		if strings.Contains(strings.Split(imp.Path, "/")[0], ".") {
			mods = append(mods, spec)
		} else {
			std = append(std, spec)
		}
	}
	slices.SortFunc(std, byPath)
	slices.SortFunc(mods, byPath)
	for _, imp := range std {
		b.WriteString("\t" + imp + "\n")
	}
	if len(std) > 0 {
		b.WriteString("\n")
	}
	for _, imp := range mods {
		b.WriteString("\t" + imp + "\n")
	}
	b.WriteString(")\n\n")
	b.WriteString("func init() {\n\tbind.Register(\n")
	b.WriteString(regs.String())
	b.WriteString("\t)\n}\n")
	b.WriteString(funcs.String())
	return format.Source([]byte(b.String()))
}

// byPath orders import specs by path, ignoring an alias.
func byPath(a, b string) int {
	return strings.Compare(a[strings.Index(a, `"`):], b[strings.Index(b, `"`):])
}

// renderRegistration writes the bind.Func of ex.
func renderRegistration(b *strings.Builder, ex export, glue string, typeString func(types.Type) string) {
	fmt.Fprintf(b, "\t\tbind.Func{Name: %q, Fn: %s", ex.script, glue)
	var keys, structs []string
	seen := map[string]bool{}
	addStruct := func(t types.Type) {
		if s := typeString(t); !seen[s] {
			seen[s] = true
			structs = append(structs, "reflect.TypeFor["+s+"]()")
		}
	}
	arg := 0
	for _, p := range ex.params {
		switch p.kind {
		case argContext:
			continue
		case argHandle:
			keys = append(keys, fmt.Sprintf("bind.KeyOf[%s](%d)", typeString(p.typ), arg))
		case argStruct:
			addStruct(p.typ)
		}
		arg++
	}
	for _, r := range ex.results {
		if r.kind == argStruct {
			addStruct(r.typ)
		}
	}
	if len(keys) > 0 {
		fmt.Fprintf(b, ", Keys: []bind.Key{%s}", strings.Join(keys, ", "))
	}
	if len(structs) > 0 {
		fmt.Fprintf(b, ", Structs: []reflect.Type{%s}", strings.Join(structs, ", "))
	}
	var params, results []string
	variadic := false
	for _, p := range ex.params {
		if p.kind == argContext {
			continue
		}
		variadic = variadic || p.kind == argComponents
		params = append(params, bindType(p, typeString))
	}
	for _, r := range ex.results {
		results = append(results, bindType(r, typeString))
	}
	if len(params) > 0 {
		fmt.Fprintf(b, ", Params: []bind.Type{%s}", strings.Join(params, ", "))
	}
	if len(results) > 0 {
		fmt.Fprintf(b, ", Results: []bind.Type{%s}", strings.Join(results, ", "))
	}
	if variadic {
		b.WriteString(", Variadic: true")
	}
	if ex.doc != "" {
		fmt.Fprintf(b, ", Doc: %q", ex.doc)
	}
	b.WriteString("},\n")
}

// bindType is the bind.Type expression of a parameter or result, for the
// compiler's checks of script calls.
func bindType(p exportParam, typeString func(types.Type) string) string {
	switch p.kind {
	case argBool:
		return "bind.Bool"
	case argInt:
		return "bind.Int"
	case argFloat:
		return "bind.Float"
	case argString:
		return "bind.String"
	case argVec2:
		return "bind.Vec2"
	case argColor:
		return "bind.Color"
	case argEntity:
		return "bind.Entity"
	case argStruct:
		return "bind.StructOf[" + typeString(p.typ) + "]()"
	}
	return "bind.Any" // a handle (or a key), components
}

// renderGlue writes the glue function of ex.
func renderGlue(b *strings.Builder, ex export, glue string, typeString func(types.Type) string) {
	nargs, variadic := 0, false
	for _, p := range ex.params {
		switch p.kind {
		case argContext:
		case argComponents:
			variadic = true
		default:
			nargs++
		}
	}
	fmt.Fprintf(b, "\n// %s is the script glue of %s, %s in scripts.\n", glue, ex.goName, ex.script)
	fmt.Fprintf(b, "func %s(c *goscript.Call) error {\n", glue)
	fmt.Fprintf(b, "\ta, err := bind.Begin(c, %q, %d, %v)\n", ex.script, nargs, variadic)
	b.WriteString("\tif err != nil {\n\t\treturn err\n\t}\n")

	var call []string
	arg := 0
	for i, p := range ex.params {
		v := fmt.Sprintf("p%d", i)
		// Name the type only where the glue writes it, so its package is
		// imported only then.
		t := func() string { return typeString(p.typ) }
		var get string
		switch p.kind {
		case argContext:
			get = "a.Context()"
		case argBool:
			get = fmt.Sprintf("a.Bool(%d)", arg)
		case argInt:
			get = fmt.Sprintf("a.Int(%d)", arg)
		case argFloat:
			get = fmt.Sprintf("a.Float(%d)", arg)
		case argString:
			get = fmt.Sprintf("a.String(%d)", arg)
		case argVec2:
			get = fmt.Sprintf("a.Vec2(%d)", arg)
		case argColor:
			get = fmt.Sprintf("a.Color(%d)", arg)
		case argEntity:
			get = fmt.Sprintf("a.Entity(%d)", arg)
		case argHandle:
			get = fmt.Sprintf("bind.Handle[%s](&a, %d)", t(), arg)
		case argStruct:
			get = fmt.Sprintf("bind.Struct[%s](&a, %d)", t(), arg)
		case argComponents:
			get = fmt.Sprintf("a.Components(%d)", arg)
		}
		if p.kind != argContext {
			arg++
		}
		fmt.Fprintf(b, "\t%s, err := %s\n\tif err != nil {\n\t\treturn err\n\t}\n", v, get)
		// The readers return bool, int64, float64 and string: other types
		// of those kinds convert.
		switch p.kind {
		case argComponents:
			v += "..."
		case argBool:
			v = convert(v, t, p.typ, types.Bool)
		case argInt:
			v = convert(v, t, p.typ, types.Int64)
		case argFloat:
			v = convert(v, t, p.typ, types.Float64)
		case argString:
			v = convert(v, t, p.typ, types.String)
		}
		call = append(call, v)
	}

	var res []string
	for i := range ex.results {
		res = append(res, fmt.Sprintf("r%d", i))
	}
	if ex.hasError {
		res = append(res, "err")
	}
	callExpr := fmt.Sprintf("%s(%s)", ex.goName, strings.Join(call, ", "))
	switch {
	case len(res) == 0:
		b.WriteString("\t" + callExpr + "\n")
	case len(ex.results) == 0:
		fmt.Fprintf(b, "\tif err := %s; err != nil {\n\t\treturn a.Err(err)\n\t}\n", callExpr)
	default:
		// err is declared already; the results are new, so := reuses it.
		fmt.Fprintf(b, "\t%s := %s\n", strings.Join(res, ", "), callExpr)
		if ex.hasError {
			b.WriteString("\tif err != nil {\n\t\treturn a.Err(err)\n\t}\n")
		}
	}
	if len(ex.results) > 0 {
		var vals []string
		for i, r := range ex.results {
			vals = append(vals, resultValue(r, fmt.Sprintf("r%d", i)))
		}
		fmt.Fprintf(b, "\ta.Return(%s)\n", strings.Join(vals, ", "))
	}
	b.WriteString("\treturn nil\n}\n")
}

// convert returns v, read as the basic kind read, converted to t (written
// ts()) unless t is that kind.
func convert(v string, ts func() string, t types.Type, read types.BasicKind) string {
	if b, ok := t.(*types.Basic); ok && b.Kind() == read {
		return v
	}
	return ts() + "(" + v + ")"
}

// resultValue converts the Go result v of kind r to a script value.
func resultValue(r exportParam, v string) string {
	switch r.kind {
	case argBool:
		return "goscript.Bool(bool(" + v + "))"
	case argInt:
		return "bind.IntValue(" + v + ")"
	case argFloat:
		return "bind.FloatValue(" + v + ")"
	case argString:
		return "goscript.String(string(" + v + "))"
	case argVec2:
		return "a.Vec2Value(" + v + ")"
	case argColor:
		return "a.ColorValue(" + v + ")"
	case argEntity:
		return "a.EntityValue(" + v + ")"
	case argHandle:
		return "bind.HandleValue(&a, " + v + ")"
	case argStruct:
		return "bind.StructValue(&a, " + v + ")"
	}
	panic("gen: no script value for argument kind")
}
