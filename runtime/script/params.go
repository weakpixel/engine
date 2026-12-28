package script

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

// ParamType is the type of a behavior parameter.
type ParamType string

// Parameter types.
const (
	ParamInt    ParamType = "int"
	ParamFloat  ParamType = "float"
	ParamBool   ParamType = "bool"
	ParamString ParamType = "string"
	ParamVec2   ParamType = "Vec2"
	ParamColor  ParamType = "Color"
	// ParamEntity is another object of the level, set in [Behavior.Refs].
	ParamEntity ParamType = "Entity"
)

// paramTypes are the value types a parameter may have, by annotation; the
// asset handle types (Sprite, Sound, Prefab, ...) are parameter types too.
var paramTypes = []ParamType{ParamInt, ParamFloat, ParamBool, ParamString, ParamVec2, ParamColor, ParamEntity}

// IsAsset reports whether t is an asset handle type (Sprite, Sound,
// Prefab, ...), whose overrides in [Behavior.Params] are asset keys.
func (t ParamType) IsAsset() bool { return handleTypeNamed(string(t)) != nil }

// AssetKind is the asset kind of an asset type's keys ("sprite",
// "runtime/sound", ...), "" for other types.
func (t ParamType) AssetKind() string {
	if h := handleTypeNamed(string(t)); h != nil {
		return h.Kind
	}
	return ""
}

// paramTypeNames lists the parameter types for errors.
func paramTypeNames() string {
	names := make([]string, 0, len(paramTypes)+len(handleTypes))
	for _, t := range paramTypes {
		names = append(names, string(t))
	}
	for _, h := range handleTypes {
		names = append(names, h.Type.Name)
	}
	return strings.Join(names, ", ")
}

// ParamMarker is the marker that describes a parameter, on the line of its
// var or in its doc comment:
//
//	var Speed = 40.0 // +script:param min=0 max=200 step=5 label="Top speed"
const ParamMarker = "+script:param"

// Param is a parameter of a behavior script: an exported top-level var,
// which the editor shows on each entity that uses the script and which each
// entity may override ([Behavior.Params]).
type Param struct {
	// Name is the var's name.
	Name string
	// Type is the annotation, or the kind of the default when the var has
	// none.
	Type ParamType
	// Default is the value the script's initializer gave the var.
	Default goscript.Value
	// Min, Max and Step bound a number in the editor (marker min=, max=,
	// step=); nil when not set.
	Min, Max, Step *float64
	// Label is the editor's label (marker label="..."); empty means Name.
	Label string
	// Enum names the values 0, 1, ... of an int parameter (marker
	// enum=idle,chase,flee); an override may use a name instead of the
	// number.
	Enum []string
	// Pos is where the var is declared.
	Pos token.Position
}

// paramsOf describes the parameters of a loaded module. It reports every
// problem (an unknown marker key, an unsupported type) and skips the
// parameters it cannot describe: those keep their default on every
// entity.
func paramsOf(mod *goscript.Module) ([]Param, error) {
	src := mod.Program().Params()
	defaults := mod.CopyParams(make([]goscript.Value, len(src)))
	out := make([]Param, len(src))
	var errs []error
	for i, sp := range src {
		p := Param{Name: sp.Name, Default: defaults[i], Pos: sp.Pos}
		if err := p.setType(sp.Type); err != nil {
			errs = append(errs, fmt.Errorf("%s: parameter %s: %w", sp.Pos, sp.Name, err))
			p.Type = ""
		}
		if err := p.parseMarkers(sp.Comment); err != nil {
			errs = append(errs, fmt.Errorf("%s: parameter %s: %w", sp.Pos, sp.Name, err))
		}
		out[i] = p
	}
	return out, errors.Join(errs...)
}

// setType sets the type from the annotation or else from the default.
func (p *Param) setType(annot string) error {
	if annot != "" {
		t := ParamType(annot)
		if !slices.Contains(paramTypes, t) && !t.IsAsset() {
			return fmt.Errorf("type %s is not a parameter type (%s)", annot, paramTypeNames())
		}
		p.Type = t
		if p.Default.IsNil() {
			p.Default = zeroParam(t)
		}
		return nil
	}
	switch p.Default.Kind() {
	case goscript.KindInt:
		p.Type = ParamInt
	case goscript.KindFloat:
		p.Type = ParamFloat
	case goscript.KindBool:
		p.Type = ParamBool
	case goscript.KindString:
		p.Type = ParamString
	default:
		switch {
		case p.Default.IsNil():
			return errors.New("needs a type or a default value")
		case isVec2(p.Default):
			p.Type = ParamVec2
		case isColor(p.Default):
			p.Type = ParamColor
		default:
			return fmt.Errorf("a %s default is not a parameter type", kindName(p.Default))
		}
	}
	return nil
}

func isVec2(v goscript.Value) bool  { _, ok := AsVec2(v); return ok }
func isColor(v goscript.Value) bool { _, ok := AsColor(v); return ok }

// zeroParam is the zero value of a parameter declared with a type only.
func zeroParam(t ParamType) goscript.Value {
	switch t {
	case ParamInt:
		return goscript.Int(0)
	case ParamFloat:
		return goscript.Float(0)
	case ParamBool:
		return goscript.Bool(false)
	case ParamString:
		return goscript.String("")
	case ParamVec2:
		return Vec2Value(xmath.Vec2{})
	case ParamColor:
		return ColorValue(0)
	}
	return goscript.Value{}
}

// parseMarkers reads the +script:param lines of comment.
func (p *Param) parseMarkers(comment string) error {
	var errs []error
	for line := range strings.Lines(comment) {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, ParamMarker)
		if !ok || (rest != "" && rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		args, err := markerArgs(rest)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, a := range args {
			if err := p.setArg(a[0], a[1]); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// setArg applies one key=value of the marker.
func (p *Param) setArg(key, val string) error {
	number := func(dst **float64) error {
		if p.Type != ParamInt && p.Type != ParamFloat {
			return fmt.Errorf("%s= needs an int or float parameter", key)
		}
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("%s=%s is not a number", key, val)
		}
		*dst = &f
		return nil
	}
	switch key {
	case "min":
		return number(&p.Min)
	case "max":
		return number(&p.Max)
	case "step":
		return number(&p.Step)
	case "label":
		p.Label = val
	case "enum":
		if p.Type != ParamInt {
			return errors.New("enum= needs an int parameter")
		}
		p.Enum = strings.Split(val, ",")
		for i, n := range p.Enum {
			if p.Enum[i] = strings.TrimSpace(n); p.Enum[i] == "" {
				return errors.New("enum= has an empty name")
			}
		}
	default:
		return fmt.Errorf("unknown marker key %q (want min, max, step, label or enum)", key)
	}
	return nil
}

// markerArgs splits ` a=1 b="x y"` into key/value pairs.
func markerArgs(s string) ([][2]string, error) {
	var out [][2]string
	for {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			return out, nil
		}
		eq := strings.IndexByte(s, '=')
		if eq <= 0 || strings.ContainsAny(s[:eq], " \t\"") {
			return nil, fmt.Errorf("marker argument %q is not key=value", strings.Fields(s)[0])
		}
		key := s[:eq]
		s = s[eq+1:]
		var val string
		if strings.HasPrefix(s, `"`) {
			q, err := strconv.QuotedPrefix(s)
			if err != nil {
				return nil, fmt.Errorf("marker argument %s: unterminated string", key)
			}
			val, _ = strconv.Unquote(q)
			s = s[len(q):]
		} else {
			end := strings.IndexAny(s, " \t")
			if end < 0 {
				end = len(s)
			}
			val, s = s[:end], s[end:]
		}
		out = append(out, [2]string{key, val})
	}
}

// convert turns an override from Behavior.Params into a value of p's type.
// An asset parameter's override is its key; convert checks it and the
// runner loads it. An entity parameter's override is in Behavior.Refs
// and never converted.
func (p *Param) convert(x any) (goscript.Value, error) {
	if p.Type.IsAsset() {
		if s, ok := x.(string); ok && s != "" {
			return goscript.String(s), nil
		}
		return goscript.Value{}, wantGot("an asset key", x)
	}
	switch p.Type {
	case ParamEntity:
		return goscript.Value{}, errors.New("an Entity parameter is set in Refs, not Params")
	case ParamInt:
		if s, ok := x.(string); ok && len(p.Enum) > 0 {
			if i := slices.Index(p.Enum, s); i >= 0 {
				return goscript.Int(int64(i)), nil
			}
			return goscript.Value{}, fmt.Errorf("%q is not one of %s", s, strings.Join(p.Enum, ", "))
		}
		f, ok := jsonNumber(x)
		if !ok || f != math.Trunc(f) || math.Abs(f) > 1<<53 {
			return goscript.Value{}, wantGot("an int", x)
		}
		return goscript.Int(int64(f)), nil
	case ParamFloat:
		f, ok := jsonNumber(x)
		if !ok {
			return goscript.Value{}, wantGot("a number", x)
		}
		return goscript.Float(f), nil
	case ParamBool:
		b, ok := x.(bool)
		if !ok {
			return goscript.Value{}, wantGot("a bool", x)
		}
		return goscript.Bool(b), nil
	case ParamString:
		s, ok := x.(string)
		if !ok {
			return goscript.Value{}, wantGot("a string", x)
		}
		return goscript.String(s), nil
	case ParamVec2:
		m, ok := x.(map[string]any)
		vx, okx := jsonNumber(m["X"])
		vy, oky := jsonNumber(m["Y"])
		if !ok || !okx || !oky || len(m) != 2 {
			return goscript.Value{}, wantGot(`{"X": x, "Y": y}`, x)
		}
		return Vec2Value(xmath.Vec2{X: float32(vx), Y: float32(vy)}), nil
	case ParamColor:
		s, ok := x.(string)
		var c gfx.Color
		if !ok || c.UnmarshalText([]byte(s)) != nil {
			return goscript.Value{}, wantGot(`a color "#rrggbbaa"`, x)
		}
		return ColorValue(c), nil
	}
	return goscript.Value{}, errors.New("the parameter has no valid type")
}

// jsonNumber returns a number decoded from JSON (float64, or json.Number
// with UseNumber).
func jsonNumber(x any) (float64, bool) {
	switch n := x.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case int:
		return float64(n), true
	}
	return 0, false
}

func wantGot(want string, x any) error {
	b, err := json.Marshal(x)
	if err != nil {
		return fmt.Errorf("want %s, got %T", want, x)
	}
	return fmt.Errorf("want %s, got %s", want, b)
}
