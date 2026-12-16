package goscript

import (
	"errors"
	"strings"
	"testing"
)

const dictDotDecls = `
type P struct { X int }

func id(v) { return v }

func get(v) { return v.a.b }
`

// TestDictDot covers d.key on dicts: reads, writes, the dicts a write
// creates, and maybe chains.
func TestDictDot(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"read", `cfg := dict{"hello": dict{"world": 1}}` + "\nreturn cfg.hello.world", "1"},
		{"missing leaf", `cfg := dict{"hello": dict{}}` + "\nreturn cfg.hello.nope", "nil"},
		{"write", `cfg := dict{"hello": dict{"world": 1}}` + "\ncfg.hello.world = 2\nreturn cfg[\"hello\"][\"world\"]", "2"},
		{"dot and brackets agree", "d := dict{}\nd.x = 1\nd[\"y\"] = 2\nreturn d[\"x\"], d.y", "1 2"},
		{"brackets for other keys", `d := dict{"max-speed": 3, 1: "one"}` + "\nreturn d[\"max-speed\"], d[1]", `3 "one"`},
		{"create", "d := dict{}\nd.a.b.c = 3\nreturn d", "map[a:map[b:map[c:3]]]"},
		{"create keeps entries", `d := dict{"a": dict{"x": 1}}` + "\nd.a.b.c = 3\nreturn d", "map[a:map[x:1 b:map[c:3]]]"},
		{"create over nil entry", `d := dict{"a": nil}` + "\nd.a.b = 1\nreturn d", "map[a:map[b:1]]"},
		{"create under index", "d := dict{}\nd.a[\"k\"] = 1\nreturn d", "map[a:map[k:1]]"},
		{"compound", `d := dict{"n": 1}` + "\nd.n += 2\nd.n++\nreturn d.n", "4"},
		{"any receiver", `return get(dict{"a": dict{"b": 5}})`, "5"},
		{"struct in dict", `d := dict{"p": P{X: 1}}` + "\nd.p.X = 2\nreturn d.p.X", "2"},
		{"dict param", `d := id(dict{})` + "\nd.a.b = 1\nreturn d.a.b", "1"},
		{"group named key", "d := dict{}\nd.comp.Box = 1\nreturn d.comp.Box, d", "1 map[comp:map[Box:1]]"},
		{"group named key alone", `d := dict{"comp": 2}` + "\nreturn d.comp", "2"},

		{"maybe missing parent", `cfg := dict{"hello": dict{}}` + "\nreturn maybe(cfg.hello.missing.world)", "nil"},
		{"maybe present", `cfg := dict{"hello": dict{"world": 1}}` + "\nreturn maybe(cfg.hello.world)", "1"},
		{"maybe index", `d := dict{"a": dict{}}` + "\nreturn maybe(d.a[\"x-y\"].b)", "nil"},
		{"maybe list item", `d := dict{"l": list{dict{"b": 7}}}` + "\nreturn maybe(d.l[0].b)", "7"},
		{"maybe nil root", "var p *P\nreturn maybe(p.X)", "nil"},
		{"maybe call root", "return maybe(id(nil).a.b)", "nil"},
		{"maybe as argument", "d := dict{}\nreturn id(maybe(d.a.b)), len(list{maybe(d.a.b)})", "nil 1"},
		{"maybe in expression", `d := dict{"a": dict{"n": 2}}` + "\nreturn maybe(d.a.n) + 1", "3"},
		{"maybe dynamic call", "f := maybe\nreturn f(3)", "3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t, "func f() {\n"+tt.body+"\n}"+dictDotDecls, nil)
			res, err := call(t, m, "f")
			if err != nil {
				t.Fatal(err)
			}
			if got := formatValues(res); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
	errs := []struct {
		name, body, want string
	}{
		{"field of nil", "d := dict{}\nreturn d.a.b", "t.gs:3:12: goscript: field b of nil"},
		{"field of int", `d := dict{"a": 1}` + "\nreturn d.a.b", "int has no field b"},
		{"create over int", `d := dict{"a": 1}` + "\nd.a.b = 2", "int has no field b"},
		{"brackets create nothing", "d := dict{}\nd[\"a\"][\"b\"] = 1", "nil"},
		{"maybe keeps type errors", `d := dict{"a": 1}` + "\nreturn maybe(d.a.b)", "int has no field b"},
		{"maybe keeps range errors", "l := list{}\nreturn maybe(l[2].b)", "index out of range"},
		{"read creates nothing", "d := dict{}\n_ = maybe(d.a.b)\nreturn d.a.b", "field b of nil"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t, "func f() {\n"+tt.body+"\n}"+dictDotDecls, nil)
			_, err := call(t, m, "f")
			var re *RuntimeError
			if !errors.As(err, &re) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v\nwant a runtime error containing %q", err, tt.want)
			}
		})
	}
	compile := []struct{ name, src, want string }{
		{"maybe without chain", "func f(x) { return maybe(x) }", "maybe needs a field or index chain"},
		{"maybe two values", "func f(d) { a, b := maybe(d.x) }", "maybe returns 1 value, want 2"},
		{"maybe two args", "func f(d) { return maybe(d.x, d.y) }", "maybe takes one field or index chain"},
		{"maybe keeps field checks", "type Q struct{ X int }\nfunc f() { q := Q{}; return maybe(q.Y) }", "Q has no field Y"},
		{"maybe scalar result is any", "type Q struct{ X int }\nfunc f() { q := Q{}; n := maybe(q.X); n = \"s\"; return n }", ""},
		{"maybe keeps reference types", "type Q struct{ X int }\nfunc f() { q := maybe(Q{}.X); r := maybe(dict{}.q); return q, r }", ""},
	}
	for _, tt := range compile {
		t.Run(tt.name, func(t *testing.T) {
			got := compileErr(tt.src)
			if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
				t.Fatalf("error = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestAllocsDictDot: reading through dict keys, writing an existing entry
// and a maybe chain allocate nothing.
func TestAllocsDictDot(t *testing.T) {
	m := load(t, `
func f(d) {
	n := d.a.b
	d.a.b = n + 1
	m := maybe(d.a.missing.x)
	return n, m
}`, nil)
	inner := NewDict()
	inner.Set(String("b"), Int(1))
	d := NewDict()
	d.Set(String("a"), inner.Value())
	f := m.Func("f")
	results := make([]Value, 2)
	args := []Value{d.Value()}
	if _, err := f.Call(args, results); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(100, func() {
		if _, err := f.Call(args, results); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("%v allocs per call, want 0", allocs)
	}
}

// BenchmarkDictRead compares a dot read of a dict entry with the bracket
// read of the same entry.
func BenchmarkDictRead(b *testing.B) {
	for _, bb := range []struct{ name, body string }{
		{"dot", "return d.a.b"},
		{"brackets", `return d["a"]["b"]`},
		{"maybe", "return maybe(d.a.b)"},
	} {
		b.Run(bb.name, func(b *testing.B) {
			prog, err := Compile("t.gs", script("t.gs", "func f(d) {\n"+bb.body+"\n}"), testEnv)
			if err != nil {
				b.Fatal(err)
			}
			m, err := New(Options{}).Load(prog)
			if err != nil {
				b.Fatal(err)
			}
			inner := NewDict()
			inner.Set(String("b"), Int(1))
			d := NewDict()
			d.Set(String("a"), inner.Value())
			f := m.Func("f")
			args, res := []Value{d.Value()}, make([]Value, 1)
			for b.Loop() {
				if _, err := f.Call(args, res); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
