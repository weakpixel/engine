package goscript

import (
	"testing"
)

const paramsSrc = `
var Speed = 40.0 // +x:param min=0 max=200

// Aggro is the range.
// +x:param label="Aggro range"
var Aggro float = 80

var (
	Name string
	hidden = 3
)

/* block
   comment */
var Count, Other = 1, 2

func Get() { return Speed }
func Set(v) { Speed = v }
`

func TestParams(t *testing.T) {
	m := load(t, paramsSrc, nil)
	type want struct{ name, typ, comment string }
	wants := []want{
		{"Speed", "", "+x:param min=0 max=200"},
		{"Aggro", "float", "Aggro is the range.\n+x:param label=\"Aggro range\""},
		{"Name", "string", ""},
		{"Count", "", "block\ncomment"},
		{"Other", "", "block\ncomment"},
	}
	ps := m.Program().Params()
	if len(ps) != len(wants) {
		t.Fatalf("%d params, want %d: %+v", len(ps), len(wants), ps)
	}
	for i, w := range wants {
		p := ps[i]
		if p.Name != w.name || p.Type != w.typ || p.Comment != w.comment {
			t.Errorf("param %d = %q %q %q, want %q %q %q", i, p.Name, p.Type, p.Comment, w.name, w.typ, w.comment)
		}
		if p.Pos.Line == 0 {
			t.Errorf("param %s has no position", p.Name)
		}
	}

	defaults := m.CopyParams(make([]Value, len(ps)))
	if f, _ := defaults[0].AsFloat(); f != 40 {
		t.Fatalf("Speed default = %v", defaults[0])
	}

	// One slice per object: swap in, call, swap out.
	a := m.CopyParams(make([]Value, len(ps)))
	b := m.CopyParams(make([]Value, len(ps)))
	b[0] = Float(7)
	m.SwapParams(b)
	if res, err := call(t, m, "Get"); err != nil || formatValues(res) != "7" {
		t.Fatalf("Get with b = %v, %v", formatValues(res), err)
	}
	if _, err := call(t, m, "Set", Float(9)); err != nil {
		t.Fatal(err)
	}
	m.SwapParams(b)
	if f, _ := b[0].AsFloat(); f != 9 {
		t.Fatalf("b's Speed after the write = %v, want 9", b[0])
	}
	m.SwapParams(a)
	if res, _ := call(t, m, "Get"); formatValues(res) != "40" {
		t.Fatalf("Get with a = %v", formatValues(res))
	}
	m.SwapParams(a)
	if res, _ := call(t, m, "Get"); formatValues(res) != "40" {
		t.Fatalf("Get after swapping a out = %v, want the default", formatValues(res))
	}

	mustPanic(t, "goscript: SwapParams: want 5 values", func() { m.SwapParams(nil) })
	mustPanic(t, "goscript: CopyParams: want 5 values", func() { m.CopyParams(make([]Value, 1)) })
}

func TestSwapParamsNoAllocs(t *testing.T) {
	m := load(t, paramsSrc, nil)
	vals := m.CopyParams(make([]Value, len(m.Program().Params())))
	if n := testing.AllocsPerRun(100, func() { m.SwapParams(vals) }); n != 0 {
		t.Fatalf("SwapParams: %v allocs/op", n)
	}
}
