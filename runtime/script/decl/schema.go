package decl

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"math"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/internal/gamemark"
	"github.com/weakpixel/engine/internal/marker"
	"github.com/weakpixel/engine/runtime/god"
)

// builder builds the schema of one component or resource.
type builder struct {
	r     *reader
	kind  kind
	label string // the type name, for messages
}

// pendingShowIf is a showIf condition waiting for the struct's siblings.
type pendingShowIf struct {
	prop  *god.TypeSchema
	pos   token.Pos
	cond  string
	label string
}

// structSchema describes a marked struct like the generator describes
// the equivalent Go struct: one property per field, in declaration order,
// none required.
func (b *builder) structSchema(st *ast.StructType) *god.TypeSchema {
	out := &god.TypeSchema{Type: "object", Properties: map[string]*god.TypeSchema{}}
	var pending []pendingShowIf
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			b.r.errorf(f.Pos(), "%s: embedded fields are not supported", b.label)
			continue
		}
		set, ds := registry.Collect(f.Doc, marker.DescribesField)
		b.r.diags(ds)
		for _, id := range f.Names {
			label := b.label + "." + id.Name
			if !token.IsExported(id.Name) {
				b.r.errorf(id.Pos(), "%s: a %s field starts upper case (it is a property of the %s)", label, b.kind, b.kind)
				continue
			}
			if _, dup := out.Properties[id.Name]; dup {
				continue // the parser of the script reports it
			}
			prop, ok := b.fieldType(label, f.Type)
			if !ok {
				continue
			}
			prop.Description = docText(f.Doc, f.Comment)
			if lines := set.Lines(markDefault); len(lines) > 0 {
				b.applyDefaults(label, prop, lines)
			}
			if mv, ok := set[markEditor]; ok && b.kind == kindResource {
				b.r.errorf(mv.Pos, "%s: +%s is for components: no editor shows a resource", label, markEditor)
			} else if ok {
				args := mv.Value.(gamemark.EditorArgs)
				h, problems := gamemark.EditorHints(args, prop)
				for _, msg := range problems {
					b.r.errorf(mv.Pos, "%s: +%s %s", label, markEditor, msg)
				}
				prop.XEditor = h
				if args.ShowIf != "" {
					pending = append(pending, pendingShowIf{prop, mv.Pos, args.ShowIf, label})
				}
			}
			out.Properties[id.Name] = prop
			out.XOrder = append(out.XOrder, id.Name)
		}
	}
	for _, p := range pending {
		cond, msg := gamemark.ShowIf(out, p.prop, p.cond)
		if msg != "" {
			b.r.errorf(p.pos, "%s: +%s showIf %q: %s", p.label, markEditor, p.cond, msg)
			continue
		}
		p.prop.XEditor.ShowIf = cond
	}
	return out
}

// assetKinds are the asset handle types scripts know, by script name, and
// their kinds.
var assetKinds = map[string]string{
	"Sprite": "sprite", "Font": "font", "Clip": "clip", "Shader": "shader",
	"Sound": "sound", "Music": "music", "Prefab": "prefab", "Effect": "effect",
	"Voice": "voice", "Dialogue": "dialogue", "Script": "script",
}

// integerBits are the fixed-size integer types narrower than 64 bits.
var integerBits = map[string]int{"int8": 8, "uint8": 8, "int16": 16, "uint16": 16, "int32": 32, "uint32": 32}

// fieldType is the schema of a field type, as the generator writes it for
// the Go type the field becomes.
func (b *builder) fieldType(label string, t ast.Expr) (*god.TypeSchema, bool) {
	id, ok := t.(*ast.Ident)
	if !ok {
		b.r.errorf(t.Pos(), "%s: a %s field has a type of its own: %s is not one (use bool, string, int, float, a sized number, Vec2, Rect, Color, Entity or an asset type)", label, b.kind, exprText(t))
		return nil, false
	}
	switch name := id.Name; {
	case name == "bool":
		return &god.TypeSchema{Type: "boolean"}, true
	case name == "string":
		return &god.TypeSchema{Type: "string"}, true
	case name == "int" || name == "int64":
		return &god.TypeSchema{Type: "integer", Format: "int64"}, true
	case name == "uint64":
		return &god.TypeSchema{Type: "integer", Format: "int64", Minimum: new(0.0)}, true
	case integerBits[name] != 0:
		bits := float64(integerBits[name])
		s := &god.TypeSchema{Type: "integer", Format: "int32"}
		if strings.HasPrefix(name, "u") {
			s.Minimum, s.Maximum = new(0.0), new(math.Pow(2, bits)-1)
		} else {
			s.Minimum, s.Maximum = new(-math.Pow(2, bits-1)), new(math.Pow(2, bits-1)-1)
		}
		return s, true
	case name == "float" || name == "float64":
		return &god.TypeSchema{Type: "number", Format: "double"}, true
	case name == "float32":
		return &god.TypeSchema{Type: "number", Format: "float"}, true
	case name == "Vec2":
		return vec2Schema(), true
	case name == "Rect":
		return &god.TypeSchema{Type: "object", Properties: map[string]*god.TypeSchema{"Min": vec2Schema(), "Max": vec2Schema()}, XOrder: []string{"Min", "Max"}}, true
	case name == "Color":
		return &god.TypeSchema{Type: "string", Format: god.FormatColor}, true
	case name == "Entity":
		return &god.TypeSchema{Type: "string", Format: god.FormatEntity, Nullable: true}, true
	case assetKinds[name] != "":
		return &god.TypeSchema{Type: "string", Format: "asset", XAsset: assetKinds[name]}, true
	case name == "uint" || name == "uintptr" || name == "byte" || name == "rune":
		b.r.errorf(t.Pos(), "%s: %s has no fixed size in a file: use uint8, uint16, uint32, uint64 or int", label, name)
	case b.kind == kindResource && (name == "any" || name == "list" || name == "dict" || name == "func"):
		b.r.errorf(t.Pos(), "%s: %s is not a resource field type (use a sized type, or keep the value in res.ScriptData)", label, name)
	case name == "any" || name == "list" || name == "dict" || name == "func":
		b.r.errorf(t.Pos(), "%s: %s is not a component field type: a component holds data the editor can show (use a sized type, or keep the value in res.ScriptData)", label, name)
	default:
		b.r.errorf(t.Pos(), "%s: %s is not a %s field type (use bool, string, int, float, a sized number, Vec2, Rect, Color, Entity or an asset type)", label, name, b.kind)
	}
	return nil, false
}

// vec2Schema is the schema of a Vec2, as the generator writes it.
func vec2Schema() *god.TypeSchema {
	return &god.TypeSchema{Type: "object", Properties: map[string]*god.TypeSchema{
		"X": {Type: "number", Format: "float"},
		"Y": {Type: "number", Format: "float"},
	}, XOrder: []string{"X", "Y"}}
}

// exprText is the source text of a type expression, for messages.
func exprText(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return "*" + exprText(e.X)
	case *ast.SelectorExpr:
		return exprText(e.X) + "." + e.Sel.Name
	case *ast.ArrayType:
		return "[]" + exprText(e.Elt)
	case *ast.MapType:
		return "map[" + exprText(e.Key) + "]" + exprText(e.Value)
	}
	return fmt.Sprintf("%T", e)
}

// applyDefaults sets the defaults of +game:default lines on prop: the bare
// form for the field itself, the path form for a member of a Vec2 or Rect
// (":X=1,Y=2", ":Min.X=0"). Values are constants written as in Go: numbers,
// strings, true and false; a Color is its "#rrggbbaa" string.
func (b *builder) applyDefaults(label string, prop *god.TypeSchema, lines []marker.Marker) {
	settings, issues := marker.PathSettings(lines)
	for _, is := range issues {
		switch is.Kind {
		case marker.PathDuplicate:
			b.r.errorf(is.Pos, "%s: +%s sets %s more than once", label, markDefault, describePath(is.Path))
		case marker.PathMixedForms:
			b.r.errorf(is.Pos, "%s: +%s mixes the field form (=value) with the path form (:path=value)", label, markDefault)
		}
	}
	if reason := notDescribed(prop); reason != "" {
		b.r.errorf(lines[0].Pos, "%s: +%s is not allowed on %s", label, markDefault, reason)
		return
	}
	for _, d := range settings {
		fail := func(format string, args ...any) {
			b.r.errorf(d.Pos, "%s: +%s%s: %s", label, markDefault, pathSuffix(d.Path), fmt.Sprintf(format, args...))
		}
		leaf := prop
		if d.Path != "" {
			for seg := range strings.SplitSeq(d.Path, ".") {
				next := leaf.Properties[seg]
				if leaf.Type != "object" || next == nil {
					fail("cannot select %s", seg)
					leaf = nil
					break
				}
				leaf = next
			}
		}
		if leaf == nil {
			continue
		}
		if leaf.Type == "object" {
			fail("set the members one by one (+%s:X=1,Y=2)", markDefault)
			continue
		}
		raw, err := scalarJSON(leaf, d.Value)
		if err == nil {
			err = leaf.Validate(raw)
		}
		if err != nil {
			fail("%v", err)
			continue
		}
		leaf.Default = raw
	}
}

// notDescribed names why a schema cannot carry a default, or returns "".
func notDescribed(s *god.TypeSchema) string {
	switch {
	case s.Format == god.FormatEntity:
		return "an entity reference (ids belong to one document)"
	case s.Format == "asset":
		return "an asset field (a new component starts without an asset)"
	}
	return ""
}

func describePath(path string) string {
	if path == "" {
		return "the field"
	}
	return "path " + path
}

func pathSuffix(path string) string {
	if path == "" {
		return ""
	}
	return ":" + path
}

// scalarJSON evaluates the constant text for the scalar schema s and
// returns its JSON.
func scalarJSON(s *god.TypeSchema, text string) (json.RawMessage, error) {
	v, err := constantOf(text)
	if err != nil {
		return nil, err
	}
	cannot := fmt.Errorf("%s cannot be used as %s", text, typeName(s))
	switch s.Type {
	case "boolean":
		if v.Kind() != constant.Bool {
			return nil, cannot
		}
		return json.RawMessage(strconv.FormatBool(constant.BoolVal(v))), nil
	case "string":
		if v.Kind() != constant.String {
			return nil, cannot
		}
		return json.Marshal(constant.StringVal(v))
	case "integer":
		iv := constant.ToInt(v)
		if iv.Kind() != constant.Int {
			return nil, cannot
		}
		if _, exact := constant.Int64Val(iv); !exact {
			return nil, fmt.Errorf("%s overflows an int", text)
		}
		return json.RawMessage(iv.ExactString()), nil
	case "number":
		fv := constant.ToFloat(v)
		if fv.Kind() != constant.Float && fv.Kind() != constant.Int {
			return nil, cannot
		}
		bits := 64
		if s.Format == "float" {
			bits = 32
		}
		f, _ := constant.Float64Val(fv)
		if bits == 32 {
			f32, _ := constant.Float32Val(fv)
			f = float64(f32)
		}
		if math.IsInf(f, 0) {
			return nil, fmt.Errorf("%s overflows %s", text, typeName(s))
		}
		return json.RawMessage(strconv.FormatFloat(f, 'g', -1, bits)), nil
	}
	return nil, cannot
}

// constantOf evaluates a constant expression: literals, true and false,
// and operators on them.
func constantOf(text string) (constant.Value, error) {
	e, err := parser.ParseExpr(text)
	if err != nil {
		return nil, fmt.Errorf("%s is not a constant", text)
	}
	var eval func(ast.Expr) (constant.Value, bool)
	eval = func(e ast.Expr) (constant.Value, bool) {
		switch e := e.(type) {
		case *ast.BasicLit:
			v := constant.MakeFromLiteral(e.Value, e.Kind, 0)
			return v, v.Kind() != constant.Unknown
		case *ast.Ident:
			switch e.Name {
			case "true":
				return constant.MakeBool(true), true
			case "false":
				return constant.MakeBool(false), true
			}
		case *ast.ParenExpr:
			return eval(e.X)
		case *ast.UnaryExpr:
			if x, ok := eval(e.X); ok && (e.Op == token.SUB || e.Op == token.ADD) && x.Kind() != constant.String && x.Kind() != constant.Bool {
				return constant.UnaryOp(e.Op, x, 0), true
			}
		}
		return nil, false
	}
	v, ok := eval(e)
	if !ok {
		return nil, fmt.Errorf("%s is not a constant (write a number, a string, true or false)", text)
	}
	return v, nil
}

// typeName names the type of a scalar schema in messages.
func typeName(s *god.TypeSchema) string {
	switch {
	case s.Format == god.FormatColor:
		return "a Color"
	case s.Type == "integer":
		return "an integer"
	case s.Type == "number":
		return "a float"
	case s.Type == "boolean":
		return "a bool"
	}
	return "a string"
}
