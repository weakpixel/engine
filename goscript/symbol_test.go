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

func TestEnvSymbols(t *testing.T) {
	env := NewEnv()
	vec := &Type{Name: "Vec", Inline: true,
		Fields:      map[string]Field{"X": {Type: ValueType{Kind: KindFloat}}},
		Methods:     map[string]func(*Call) error{"Len": func(*Call) error { return nil }},
		MethodTypes: map[string]Signature{"Len": {Results: []ValueType{{Kind: KindFloat}}}},
	}
	env.Type(vec)
	world := &Type{Name: "World", Methods: map[string]func(*Call) error{"Spawn": func(*Call) error { return nil }}}
	env.Type(world)
	w := struct{}{}
	env.Global("world", HostValue(world, &w))
	env.Global("math.Pi", Float(3.14))
	env.Global("dir.Up", vec.Make(0))
	env.TypedFunc("sound.Play", Signature{Params: []ValueType{{Kind: KindString}}}, func(*Call) error { return nil })
	env.Func("clamp", func(*Call) error { return nil })
	env.Doc("sound.Play", "Plays a sound.")
	env.Doc("world.Spawn", "Spawns an entity.")
	env.Doc("Vec.Len", "Returns the length.")

	got := map[string]Symbol{}
	var names []string
	for _, s := range env.Symbols() {
		got[s.Name] = s
		names = append(names, s.Name)
	}
	want := []Symbol{
		{Name: "Vec", Kind: SymbolType},
		{Name: "Vec.Len", Kind: SymbolMethod, Signature: "Len() float", Doc: "Returns the length."},
		{Name: "Vec.X", Kind: SymbolField, Type: "float"},
		{Name: "World", Kind: SymbolType},
		{Name: "World.Spawn", Kind: SymbolMethod},
		{Name: "clamp", Kind: SymbolFunc},
		{Name: "dir.Up", Kind: SymbolConst, Type: "Vec"},
		{Name: "dir.Up.Len", Kind: SymbolMethod, Signature: "Len() float", Doc: "Returns the length."},
		{Name: "dir.Up.X", Kind: SymbolField, Type: "float"},
		{Name: "math.Pi", Kind: SymbolConst, Type: "float"},
		{Name: "sound.Play", Kind: SymbolFunc, Signature: "Play(string)", Doc: "Plays a sound."},
		{Name: "world", Kind: SymbolVar, Type: "World"},
		{Name: "world.Spawn", Kind: SymbolMethod, Doc: "Spawns an entity."},
	}
	if len(names) != len(want) {
		t.Errorf("got %d symbols %v, want %d", len(names), names, len(want))
	}
	for i, w := range want {
		if i < len(names) && names[i] != w.Name {
			t.Errorf("symbol %d = %q, want %q (sorted)", i, names[i], w.Name)
		}
		if g := got[w.Name]; g != w {
			t.Errorf("%s = %+v, want %+v", w.Name, g, w)
		}
	}
}
