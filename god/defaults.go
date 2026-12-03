package god

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
)

// Fill returns raw with every property it leaves out filled in: a missing
// property of an object with Properties takes the [TypeSchema.InitialValue]
// of its schema (its Default, else its zero value), and a present object
// value is filled the same way, recursively. Arrays and maps are values: a
// present one is kept whole. Runtime properties and pointer properties
// without a Default stay absent (nil is their zero value). This is how
// [DecodeComponent] reads a component, so a file may leave out any field; see
// doc/guide/god/game-object-definition.md#defaults.
//
// Fill does not validate: unknown properties and wrong types pass through
// for [TypeSchema.Validate] to report. It returns raw itself, without
// allocating beyond the parse, when nothing is missing, and an error only
// when raw is not JSON. Not for per-tick paths: it parses raw.
func (s *TypeSchema) Fill(raw json.RawMessage) (json.RawMessage, error) {
	if !s.fillable() {
		return raw, nil
	}
	v, err := decodeJSON(raw)
	if err != nil {
		return nil, err
	}
	v, changed := s.fill(v)
	if !changed {
		return raw, nil
	}
	return json.Marshal(v)
}

// fillable reports whether Fill can add anything to a value of s: only an
// object with Properties can miss one.
func (s *TypeSchema) fillable() bool {
	return s != nil && s.Type == "object" && len(s.Properties) > 0
}

func (s *TypeSchema) fill(v any) (any, bool) {
	m, ok := v.(map[string]any)
	if !ok || !s.fillable() {
		return v, false
	}
	changed := false
	for name, p := range s.Properties {
		pv, present := m[name]
		if !present {
			if p == nil || p.XRuntime || p.isUnsetPointer() {
				continue
			}
			m[name] = p.initial()
			changed = true
			continue
		}
		if nv, c := p.fill(pv); c {
			m[name] = nv
			changed = true
		}
	}
	return m, changed
}

// Prune is the inverse of [TypeSchema.Fill], for writing: it leaves out every
// property of an object with Properties whose value equals the property's
// initial value (numbers compared by value, so 1 equals 1.0), and prunes the
// object values that differ the same way, recursively. Properties listed in
// Required are always kept (generated schemas list none). A pointer property
// without a Default is left out when it is null. Arrays, maps and scalars are
// written whole. So a component equal to its initial value becomes {}, and a
// Transform at (40, 96) becomes {"Pos":{"X":40,"Y":96}}.
//
// Prune(Fill(raw)) equals Prune(raw). Prune returns compact JSON
// with sorted keys for objects (raw itself for any other schema), and an
// error only when raw is not JSON. Not for per-tick paths.
func (s *TypeSchema) Prune(raw json.RawMessage) (json.RawMessage, error) {
	if !s.fillable() {
		return raw, nil
	}
	v, err := decodeJSON(raw)
	if err != nil {
		return nil, err
	}
	return json.Marshal(s.prune(v))
}

func (s *TypeSchema) prune(v any) any {
	m, ok := v.(map[string]any)
	if !ok || !s.fillable() {
		return v
	}
	for name, pv := range m {
		p := s.Properties[name]
		if p == nil {
			continue // unknown: left for Validate to report
		}
		if p.isDefault(pv) && !slices.Contains(s.Required, name) {
			delete(m, name)
			continue
		}
		m[name] = p.prune(pv)
	}
	return m
}

// IsDefault reports whether raw is what a property of this schema stands for
// when a file leaves it out (see [TypeSchema.Fill]): null for a pointer
// without a Default, else the initial value, numbers compared by value. An
// editor uses it to remove a property that is set back to its default. It is
// false for runtime properties and for raw that is not JSON.
func (s *TypeSchema) IsDefault(raw json.RawMessage) bool {
	v, err := decodeJSON(raw)
	return err == nil && s.isDefault(v)
}

// isDefault reports whether v is what the property would be if it were left
// out of a file: null for a pointer without a Default, else the initial
// value. Runtime properties are never authored, so they are never dropped
// here (Validate reports them).
func (s *TypeSchema) isDefault(v any) bool {
	switch {
	case s == nil || s.XRuntime:
		return false
	case s.isUnsetPointer():
		return v == nil
	}
	want, err := decodeJSON(s.InitialValue())
	if err != nil {
		return false
	}
	return jsonValueEqual(normalizeNumbers(v), normalizeNumbers(want))
}

// decodeJSON parses raw with numbers as json.Number, so integers keep every
// digit through Fill and Prune.
func decodeJSON(raw json.RawMessage) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// normalizeNumbers turns json.Number into float64 for comparing by value.
func normalizeNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return string(x)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = normalizeNumbers(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = normalizeNumbers(e)
		}
		return out
	}
	return v
}

func jsonValueEqual(a, b any) bool { return reflect.DeepEqual(a, b) }
