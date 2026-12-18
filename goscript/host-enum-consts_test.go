package goscript

import "testing"

// TestInlineHostConstsOfOtherTypes checks that two host constants with the
// same bits but of different inline types stay different in one function:
// the constant pool must not merge them.
func TestInlineHostConstsOfOtherTypes(t *testing.T) {
	env := NewEnv()
	a := &Type{Name: "EnumA", Inline: true}
	b := &Type{Name: "EnumB", Inline: true}
	env.Type(a)
	env.Type(b)
	env.Global("enum.A2", a.Make(2))
	env.Global("enum.B2", b.Make(2))
	env.Func("enum.Type", func(c *Call) error {
		if _, ok := a.Bits(c.Arg(0)); ok {
			c.Return(String("A"))
		} else {
			c.Return(String("B"))
		}
		return nil
	})
	prog, err := Compile("t.gs", script("t.gs", `func f() { return enum.Type(enum.A2), enum.Type(enum.B2) }`), env)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	res, err := call(t, m, "f")
	if err != nil {
		t.Fatal(err)
	}
	if a, b := res[0].String(), res[1].String(); a != "A" || b != "B" {
		t.Errorf("got %s %s, want A B", a, b)
	}
}
