package worldfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Prop is one custom property.
type Prop struct {
	Name string
	// Value is a string, a bool, an int (a number written without a
	// fraction or an exponent) or a float64.
	Value any

	// bad is why the property is not valid, "" when it is. The world's check
	// reports it with its path.
	bad string
}

// Props are the custom properties of a world, a layer or a room, in file
// order. The engine gives them no meaning; games read them. Getters scan the
// list and allocate nothing.
type Props []Prop

// Get returns the value of the property name (see [Prop.Value]).
func (p Props) Get(name string) (any, bool) {
	for i := range p {
		if p[i].Name == name {
			return p[i].Value, true
		}
	}
	return nil, false
}

// String returns a string property; ok is false for a missing property and
// for one of another type, as with every getter.
func (p Props) String(name string) (v string, ok bool) {
	x, _ := p.Get(name)
	v, ok = x.(string)
	return v, ok
}

// Bool returns a bool property.
func (p Props) Bool(name string) (v, ok bool) {
	x, _ := p.Get(name)
	v, ok = x.(bool)
	return v, ok
}

// Int returns a number property without a fraction: 2 and also 2.0.
func (p Props) Int(name string) (int, bool) {
	x, _ := p.Get(name)
	switch x := x.(type) {
	case int:
		return x, true
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			return int(x), true
		}
	}
	return 0, false
}

// Float returns a number property.
func (p Props) Float(name string) (float64, bool) {
	x, _ := p.Get(name)
	switch x := x.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	}
	return 0, false
}

// Color returns a string property that is a color, "#rrggbb" or "#rrggbbaa".
func (p Props) Color(name string) (Color, bool) {
	s, _ := p.String(name)
	if s == "" {
		return Color{}, false
	}
	c, err := ParseColor(s)
	return c, err == nil
}

// Merge returns p with the properties of over: one that p has takes over's
// value, whatever its type, and the others follow. A room inherits its
// world's properties this way. The result shares nothing with p and over.
func (p Props) Merge(over Props) Props {
	out := slices.Clone(p)
	for _, o := range over {
		i := slices.IndexFunc(out, func(q Prop) bool { return q.Name == o.Name })
		if i < 0 {
			out = append(out, o)
		} else {
			out[i] = o
		}
	}
	return out
}

// UnmarshalJSON decodes the object and keeps its order. Values a property
// cannot have are kept as problems for the world's check, which knows where
// the object is.
func (p *Props) UnmarshalJSON(data []byte) error {
	*p = nil
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil {
		return err
	} else if t != json.Delim('{') {
		*p = Props{{bad: "want an object of names and values"}}
		return nil
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		prop := Prop{Name: name.(string)}
		if v, err := ParsePropValue(raw); err != nil {
			prop.bad = err.Error()
		} else {
			prop.Value = v
		}
		*p = append(*p, prop)
	}
	return nil
}

// ParsePropValue reads the JSON text of a property's value (see
// [Prop.Value]). null, a list and an object are errors.
func ParsePropValue(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	switch v := v.(type) {
	case string, bool:
		return v, nil
	case json.Number:
		if i, err := strconv.Atoi(v.String()); err == nil {
			return i, nil
		}
		f, err := v.Float64()
		if err != nil {
			return nil, fmt.Errorf("the number %s is out of range", v)
		}
		return f, nil
	}
	return nil, errors.New("want a string, a number or a bool")
}

// PropValueJSON returns the JSON text of a property's value, which
// [ParsePropValue] reads back to the same value: a whole float64 is written
// with a fraction. Another type than [Prop.Value] names is an error, and so
// is a number JSON cannot hold.
func PropValueJSON(v any) ([]byte, error) {
	switch v := v.(type) {
	case string:
		// Files are read by people: keep <, > and & as they are.
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		err := enc.Encode(v)
		return bytes.TrimSuffix(b.Bytes(), []byte("\n")), err
	case float64:
		b, err := json.Marshal(v)
		if err == nil && !strings.ContainsAny(string(b), ".eE") {
			b = append(b, ".0"...)
		}
		return b, err
	case bool, int:
		return json.Marshal(v)
	}
	return nil, fmt.Errorf("a property is a string, an int, a float64 or a bool, got %T", v)
}

// MarshalJSON writes the properties in their order.
func (p Props) MarshalJSON() ([]byte, error) {
	b := []byte{'{'}
	for i, prop := range p {
		name, err := PropValueJSON(prop.Name)
		if err != nil {
			return nil, err
		}
		value, err := PropValueJSON(prop.Value)
		if err != nil {
			return nil, fmt.Errorf("property %q: %w", prop.Name, err)
		}
		if i > 0 {
			b = append(b, ',')
		}
		b = append(append(append(b, name...), ':'), value...)
	}
	return append(b, '}'), nil
}

// check reports values a property cannot have, empty names and duplicates.
func (p Props) check(e *errs, path string) {
	for i, prop := range p {
		at := path
		if prop.Name != "" {
			at += "." + prop.Name
		}
		switch {
		case prop.bad != "":
			e.add(at, "%s", prop.bad)
		case prop.Name == "":
			e.add(path, "a property needs a name")
		case slices.ContainsFunc(p[:i], func(q Prop) bool { return q.Name == prop.Name }):
			e.add(at, "duplicate name")
		}
	}
}
