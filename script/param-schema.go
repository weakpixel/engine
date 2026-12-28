package script

import (
	"encoding/json"
	"fmt"

	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/goscript"
)

// ParamsOf loads prog into a throwaway module and describes its
// parameters, as a behavior runner would: for tools such as the level
// editor, which show a script's parameters before anything runs it. The
// module's top-level initializers run outside a script call, so one that
// touches the world (world.Spawn, a component) fails with an error instead
// of changing the game. Problems with markers or types are returned joined,
// next to the parameters that could be described.
func (rt *Runtime) ParamsOf(prog *goscript.Program) ([]Param, error) {
	if prog == nil {
		return nil, fmt.Errorf("script: no compiled program")
	}
	mod, err := rt.vm.Load(prog)
	if err != nil {
		return nil, err
	}
	return paramsOf(mod)
}

// ParamSchema returns the GOD schema of a [Behavior.Params] for a script
// with params: an object with one property per parameter, in script order
// (x-editor order), each with the script's default, its label (x-editor
// name), min, max and step, enums as x-enum. A Vec2 is an object of X and
// Y, a Color a string of format color, an asset parameter a string of
// format asset with its kind (x-asset) and no default. Entity parameters
// are in [RefSchema], and parameters without a type are left out. Editors
// draw overrides with it; the runtime does not validate Params against it.
func ParamSchema(params []Param) *god.TypeSchema {
	out := &god.TypeSchema{Type: "object", Nullable: true, Properties: map[string]*god.TypeSchema{}}
	for i, p := range params {
		ts := paramTypeSchema(p)
		if ts == nil {
			continue
		}
		order := i
		ts.XEditor = &god.EditorHints{Name: p.Label, Min: p.Min, Max: p.Max, Step: p.Step, Order: &order}
		if def := paramJSON(p.Default); def != nil {
			if b, err := json.Marshal(def); err == nil {
				ts.Default = b
			}
		}
		out.Properties[p.Name] = ts
	}
	return out
}

// RefSchema returns the GOD schema of a [Behavior.Refs] for a script with
// params: an object with one nullable entity reference per Entity
// parameter, with its label and script order (x-editor name and order).
func RefSchema(params []Param) *god.TypeSchema {
	out := &god.TypeSchema{Type: "object", Nullable: true, Properties: map[string]*god.TypeSchema{}}
	for i, p := range params {
		if p.Type != ParamEntity {
			continue
		}
		order := i
		out.Properties[p.Name] = &god.TypeSchema{
			Type: "string", Format: god.FormatEntity, Nullable: true,
			XEditor: &god.EditorHints{Name: p.Label, Order: &order},
		}
	}
	return out
}

// paramTypeSchema is the schema of one parameter's type.
func paramTypeSchema(p Param) *god.TypeSchema {
	if kind := p.Type.AssetKind(); kind != "" {
		return &god.TypeSchema{Type: "string", Format: "asset", XAsset: kind}
	}
	switch p.Type {
	case ParamInt:
		ts := &god.TypeSchema{Type: "integer"}
		for i, name := range p.Enum {
			ts.XEnum = append(ts.XEnum, god.EnumValue{Value: int64(i), Name: name})
		}
		return ts
	case ParamFloat:
		return &god.TypeSchema{Type: "number"}
	case ParamBool:
		return &god.TypeSchema{Type: "boolean"}
	case ParamString:
		return &god.TypeSchema{Type: "string"}
	case ParamVec2:
		return &god.TypeSchema{Type: "object", Properties: map[string]*god.TypeSchema{
			"X": {Type: "number"}, "Y": {Type: "number"},
		}}
	case ParamColor:
		return &god.TypeSchema{Type: "string", Format: god.FormatColor}
	}
	return nil
}

// paramJSON is a parameter value as Params holds it in JSON.
func paramJSON(v goscript.Value) any {
	if vec, ok := AsVec2(v); ok {
		return map[string]float32{"X": vec.X, "Y": vec.Y}
	}
	if c, ok := AsColor(v); ok {
		text, _ := c.MarshalText()
		return string(text)
	}
	switch v.Kind() {
	case goscript.KindInt:
		i, _ := v.AsInt()
		return i
	case goscript.KindFloat:
		f, _ := v.AsFloat()
		return f
	case goscript.KindBool:
		b, _ := v.AsBool()
		return b
	case goscript.KindString:
		s, _ := v.AsString()
		return s
	}
	return nil
}
