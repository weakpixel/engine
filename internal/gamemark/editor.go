// Package gamemark holds the meaning of the +game: markers that the
// generator (Go structs) and package script/decl (components of script
// libraries) both read: the arguments of +game:component and +game:editor,
// and how editor hints are checked against a property's schema. It depends
// on the standard library and god only.
package gamemark

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/runtime/god"
)

// Marker names, without the leading "+".
const (
	Component = "game:component"
	Resource  = "game:resource"
	Editor    = "game:editor"
	Default   = "game:default"
)

// ComponentArgs are the optional arguments of +game:component on a type:
// the component's identity, and whether editors hide it.
type ComponentArgs struct {
	Group string `marker:"group,optional"`
	Name  string `marker:"name,optional"`
	// Internal marks runtime state that editors do not show: only features
	// add or remove it.
	Internal bool `marker:"internal,optional"`
}

// ResourceArgs are the optional arguments of +game:resource on a type of a
// script library: the resource's identity.
type ResourceArgs struct {
	Group string `marker:"group,optional"`
	Name  string `marker:"name,optional"`
}

// EditorArgs are the arguments of +game:editor, all optional. The numbers
// are pointers: nil means "not set", which differs from 0.
type EditorArgs struct {
	Name   string   `marker:"name,optional"`
	Min    *float64 `marker:"min"`
	Max    *float64 `marker:"max"`
	Step   *float64 `marker:"step"`
	Unit   string   `marker:"unit,optional"`
	Order  *int     `marker:"order"`
	Color  bool     `marker:"color,optional"`
	Hidden bool     `marker:"hidden,optional"`
	ShowIf string   `marker:"showIf,optional"`
}

// EditorHints returns the hints of args for a property of schema prop, and
// the problems that keep a hint from taking effect, worded to follow
// "+game:editor ". The ShowIf condition is not resolved here: it names a
// sibling, so the caller resolves it with [ShowIf] once the struct's
// properties exist.
func EditorHints(args EditorArgs, prop *god.TypeSchema) (*god.EditorHints, []string) {
	h := &god.EditorHints{Name: args.Name, Unit: args.Unit, Color: args.Color, Hidden: args.Hidden}
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	for _, f := range []struct {
		name string
		src  *float64
		dst  **float64
	}{{"min", args.Min, &h.Min}, {"max", args.Max, &h.Max}, {"step", args.Step, &h.Step}} {
		if f.src == nil {
			continue
		}
		if math.IsNaN(*f.src) || math.IsInf(*f.src, 0) {
			bad("%s %v is not a finite number", f.name, *f.src)
			continue
		}
		*f.dst = f.src
	}
	if h.Min != nil && h.Max != nil && *h.Min > *h.Max {
		bad("min %v is above max %v", *h.Min, *h.Max)
	}
	if h.Step != nil && *h.Step <= 0 {
		bad("step must be above 0")
	}
	h.Order = args.Order
	if (h.Min != nil || h.Max != nil || h.Step != nil || h.Unit == god.UnitDegrees) && !Numeric(prop) {
		bad("min, max, step and unit=deg need a number, or an array or object of numbers")
	}
	if h.Color && !ColorShaped(prop) {
		bad("color needs a gfx.Color, an integer (0xRRGGBBAA), an object with R, G, B (and A) or an array of 3 or 4 numbers")
	}
	if prop.XRuntime && (h.Hidden || args.ShowIf != "") {
		bad("hidden and showIf are not needed on a runtime field (the editor never shows it)")
	}
	return h, problems
}

// Numeric reports whether prop is a number, or an array or object whose
// elements are all numbers.
func Numeric(prop *god.TypeSchema) bool {
	switch {
	case prop.Type == "number" || prop.Type == "integer":
		return true
	case prop.Type == "array" && prop.Items != nil:
		return Numeric(prop.Items)
	case prop.Type == "object" && len(prop.Properties) > 0 && prop.AdditionalProperties == nil:
		for _, p := range prop.Properties {
			if !Numeric(p) {
				return false
			}
		}
		return true
	}
	return false
}

// ColorShaped reports whether prop can be edited as a color: a color
// string, an integer packed as 0xRRGGBBAA, an object with the number
// properties R, G, B and optionally A, or an array of 3 or 4 numbers.
func ColorShaped(prop *god.TypeSchema) bool {
	switch prop.Type {
	case "string":
		return prop.Format == god.FormatColor
	case "integer":
		return len(prop.XEnum) == 0
	case "array":
		return prop.Items != nil && Numeric(prop.Items) && prop.Items.Type != "array" &&
			prop.MinItems != nil && *prop.MinItems >= 3 && *prop.MinItems <= 4
	case "object":
		for _, k := range []string{"R", "G", "B"} {
			if p := prop.Properties[k]; p == nil || !Numeric(p) {
				return false
			}
		}
		return len(prop.Properties) == 3 || len(prop.Properties) == 4 && prop.Properties["A"] != nil
	}
	return false
}

// ShowIf resolves the showIf condition cond of property prop against its
// siblings, the properties of out. A condition names a sibling by its JSON
// name: "Field", "!Field", "Field=Value" or "Field!=Value". It returns the
// condition, or a problem worded to follow `+game:editor showIf "<cond>": `.
func ShowIf(out, prop *god.TypeSchema, cond string) (*god.ShowIf, string) {
	field, value, hasValue := strings.Cut(cond, "=")
	not := strings.HasPrefix(field, "!")
	field = strings.TrimPrefix(field, "!")
	if hasValue && strings.HasSuffix(field, "!") { // Field!=Value
		field, not = strings.TrimSuffix(field, "!"), true
	}
	field, value = strings.TrimSpace(field), strings.TrimSpace(value)
	sib := out.Properties[field]
	if sib == nil || sib == prop {
		return nil, fmt.Sprintf("%q is not another property of the same struct (use its JSON name)", field)
	}
	c := &god.ShowIf{Field: field, Not: not}
	if hasValue {
		eq, err := showIfValue(sib, value)
		if err != "" {
			return nil, err
		}
		c.Equals = eq
	} else if sib.Type != "boolean" && sib.Type != "integer" && sib.Type != "number" && sib.Type != "string" {
		return nil, fmt.Sprintf("%q is not a boolean, number or string", field)
	}
	return c, ""
}

// showIfValue is the JSON value text names for the sibling schema sib: an
// enum constant name or an integer for an integer, true or false for a
// boolean, a number, or a string.
func showIfValue(sib *god.TypeSchema, text string) (json.RawMessage, string) {
	switch {
	case text == "":
		return nil, "missing value after '='"
	case sib.Type == "boolean":
		if text != "true" && text != "false" {
			return nil, "a boolean is compared with true or false"
		}
		return json.RawMessage(text), ""
	case sib.Type == "integer" && len(sib.XEnum) > 0:
		if i := slices.IndexFunc(sib.XEnum, func(e god.EnumValue) bool { return e.Name == text }); i >= 0 {
			return json.RawMessage(strconv.FormatInt(sib.XEnum[i].Value, 10)), ""
		}
		if n, err := strconv.ParseInt(text, 0, 64); err == nil && slices.ContainsFunc(sib.XEnum, func(e god.EnumValue) bool { return e.Value == n }) {
			return json.RawMessage(strconv.FormatInt(n, 10)), ""
		}
		return nil, "\"" + text + "\" is not a constant of the sibling's enum"
	case sib.Type == "integer":
		n, err := strconv.ParseInt(text, 0, 64)
		if err != nil {
			return nil, "\"" + text + "\" is not an integer"
		}
		return json.RawMessage(strconv.FormatInt(n, 10)), ""
	case sib.Type == "number":
		n, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, "\"" + text + "\" is not a number"
		}
		return json.RawMessage(strconv.FormatFloat(n, 'g', -1, 64)), ""
	case sib.Type == "string" && sib.Format == "":
		data, _ := json.Marshal(strings.Trim(text, `"`))
		return data, ""
	}
	return nil, "the sibling is not a boolean, number, enum or string"
}
