package goscript

import (
	"slices"
	"strings"
)

// SymbolKind says what a [Symbol] names.
type SymbolKind uint8

const (
	// SymbolFunc is a function: a built-in or a host function.
	SymbolFunc SymbolKind = iota + 1
	// SymbolConst is a constant value, such as ebiten.KeyA: a global
	// that is a number, string, bool or inline host value.
	SymbolConst
	// SymbolVar is a global that is not a constant, such as world.
	SymbolVar
	// SymbolType is a named host type, such as Vec2 or comp.Transform.
	SymbolType
	// SymbolField is a field of a global or a named host type, such as
	// res.ScriptData or comp.Transform.Pos.
	SymbolField
	// SymbolMethod is a method of a global or a named host type, such as
	// world.Query or Vec2.Len.
	SymbolMethod
)

// Symbol describes one name a script can use, for tools such as an editor's
// completion list. It is plain data: it holds no reference into an [Env] and
// changing it changes nothing in a script.
type Symbol struct {
	// Name is the full script name: "len", "ebiten.IsKeyPressed",
	// "ebiten.KeyA". A field or method is named after its global or type:
	// "world.Query", "Vec2.Len", "comp.Transform.Pos".
	Name string
	Kind SymbolKind
	// Signature is a function's or method's call form with its name and
	// without its namespace, such as "len(value) int" or
	// "IsKeyPressed(ebiten.Key) bool"; empty for other kinds and for a
	// function registered without a [Signature].
	Signature string
	// Type is the type of a constant, variable or field, such as
	// "ebiten.Key"; empty for other kinds and for a field of any type.
	Type string
	// Doc says what the name does, in one or a few sentences.
	Doc string
}

// Builtins returns the built-in functions of the universe scope with their
// signatures and docs, in a fixed order. The result is a new slice on each
// call, so the caller may keep or change it. It costs one small allocation.
func Builtins() []Symbol {
	out := make([]Symbol, len(builtinSpecs))
	for i, s := range builtinSpecs {
		out[i] = Symbol{Name: s.name, Kind: SymbolFunc, Signature: s.signature, Doc: s.doc}
	}
	return out
}

// String returns the type as a script spells it: "int", "list", a host
// type's name such as "ebiten.Key", and "any" for the zero ValueType.
func (t ValueType) String() string {
	switch {
	case t.Host != nil:
		return t.Host.Name
	case t.Kind == KindNil:
		return "any"
	}
	return t.Kind.String()
}

// String returns the signature in Go's form without parameter names:
// "(ebiten.Key) bool", "() (int, int)", "(string, ...any)". A tool puts
// the function's name in front of it.
func (s Signature) String() string {
	var b strings.Builder
	b.WriteByte('(')
	for i, p := range s.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		if s.Variadic && i == len(s.Params)-1 {
			b.WriteString("...")
		}
		b.WriteString(p.String())
	}
	b.WriteByte(')')
	switch len(s.Results) {
	case 0:
	case 1:
		b.WriteString(" " + s.Results[0].String())
	default:
		b.WriteString(" (")
		for i, r := range s.Results {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(r.String())
		}
		b.WriteByte(')')
	}
	return b.String()
}

// Doc records the doc of a registered name for [Env.Symbols]: a function,
// global or type ("world"), or a member of a global's or a named type's
// type ("world.Query", "Vec2.Len"). It changes nothing in a script. A later
// call for the same name replaces the doc. It is safe to call while
// scripts compile.
func (e *Env) Doc(name, text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.docs[name] = text
}

// Symbols lists what is registered in e, for tools such as an editor's
// completion: every host function, global and named host type, and the
// fields and methods of the type of each global and of each named type,
// with the docs given to [Env.Doc], sorted by name. Field types and
// method signatures come from [Field.Type] and [Type.MethodTypes]. Types
// registered with [Env.FieldType] are not listed: scripts cannot name
// them. The result is a new slice; it costs a walk over e.
func (e *Env) Symbols() []Symbol {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var out []Symbol
	for name := range e.funcs {
		s := Symbol{Name: name, Kind: SymbolFunc, Doc: e.docs[name]}
		if sig, ok := e.sigs[name]; ok {
			s.Signature = lastPart(name) + sig.String()
		}
		out = append(out, s)
	}
	for name, v := range e.globals {
		t, _ := HostTypeOf(v)
		s := Symbol{Name: name, Kind: SymbolVar, Doc: e.docs[name]}
		switch {
		case t != nil:
			s.Type = t.Name
			if t.Inline {
				s.Kind = SymbolConst
			}
		case v.Kind() != KindNil:
			s.Type = v.Kind().String()
			if k := v.Kind(); k == KindInt || k == KindFloat || k == KindString || k == KindBool {
				s.Kind = SymbolConst
			}
		}
		out = append(out, s)
		if t != nil {
			out = e.appendMembers(out, name, t, t.Name)
		}
	}
	for name, t := range e.types {
		out = append(out, Symbol{Name: name, Kind: SymbolType, Doc: e.docs[name]})
		out = e.appendMembers(out, name, t, "")
	}
	slices.SortFunc(out, func(a, b Symbol) int { return strings.Compare(a.Name, b.Name) })
	return slices.CompactFunc(out, func(a, b Symbol) bool { return a.Name == b.Name })
}

// appendMembers appends the fields and methods of t, named owner.Member.
// A member without a doc of its own takes the doc of typeName.Member, so
// the members of a global are documented once, on their type.
func (e *Env) appendMembers(out []Symbol, owner string, t *Type, typeName string) []Symbol {
	doc := func(full, name string) string {
		if d, ok := e.docs[full]; ok || typeName == "" {
			return d
		}
		return e.docs[typeName+"."+name]
	}
	for name, f := range t.Fields {
		full := owner + "." + name
		s := Symbol{Name: full, Kind: SymbolField, Doc: doc(full, name)}
		if f.Type != (ValueType{}) {
			s.Type = f.Type.String()
		}
		out = append(out, s)
	}
	for name := range t.Methods {
		full := owner + "." + name
		s := Symbol{Name: full, Kind: SymbolMethod, Doc: doc(full, name)}
		if sig, ok := t.MethodTypes[name]; ok {
			s.Signature = name + sig.String()
		}
		out = append(out, s)
	}
	return out
}

// lastPart is the name after the last dot: "Play" of "sound.Play".
func lastPart(name string) string { return name[strings.LastIndexByte(name, '.')+1:] }
