package goscript

import "testing"

func TestBuiltins(t *testing.T) {
	got := Builtins()
	if len(got) != int(numBuiltins) {
		t.Fatalf("got %d built-ins, want %d", len(got), numBuiltins)
	}
	for i, s := range got {
		spec := builtinSpecs[i]
		if s.Name != spec.name || s.Signature != spec.signature || s.Doc != spec.doc || s.Kind != SymbolFunc || s.Type != "" {
			t.Errorf("built-in %d = %+v, want %q %q", i, s, spec.name, spec.signature)
		}
	}
	got[0].Name = "changed"
	if again := Builtins(); again[0].Name != builtinSpecs[0].name {
		t.Errorf("changing a result changed the next one: %q", again[0].Name)
	}
}

func TestSignatureString(t *testing.T) {
	host := &Type{Name: "ebiten.Key"}
	tInt := ValueType{Kind: KindInt}
	tests := []struct {
		name string
		sig  Signature
		want string
	}{
		{"empty", Signature{}, "()"},
		{"one result", Signature{Params: []ValueType{HostValueType(host)}, Results: []ValueType{{Kind: KindBool}}}, "(ebiten.Key) bool"},
		{"two results", Signature{Results: []ValueType{tInt, tInt}}, "() (int, int)"},
		{"no result", Signature{Params: []ValueType{tInt, {Kind: KindFloat}}}, "(int, float)"},
		{"variadic any", Signature{Params: []ValueType{{Kind: KindString}, {}}, Variadic: true}, "(string, ...any)"},
		{"list", Signature{Params: []ValueType{{Kind: KindList}}, Results: []ValueType{{Kind: KindList}}}, "(list) list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.sig.String(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
