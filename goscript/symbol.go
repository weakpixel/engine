package goscript

import "strings"

// SymbolKind says what a [Symbol] names.
type SymbolKind uint8

const (
	// SymbolFunc is a function: a built-in or a host function.
	SymbolFunc SymbolKind = iota + 1
	// SymbolConst is a constant value, such as ebiten.KeyA.
	SymbolConst
)

// Symbol describes one name a script can use, for tools such as an editor's
// completion list. It is plain data: it holds no reference into an [Env] and
// changing it changes nothing in a script.
type Symbol struct {
	// Name is the full script name: "len", "ebiten.IsKeyPressed",
	// "ebiten.KeyA".
	Name string
	Kind SymbolKind
	// Signature is a function's call form with its name and without its
	// namespace, such as "len(value) int" or "IsKeyPressed(ebiten.Key) bool";
	// empty for a constant.
	Signature string
	// Type is a constant's type, such as "ebiten.Key"; empty for a function.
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
