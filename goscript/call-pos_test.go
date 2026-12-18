package goscript

import (
	"go/token"
	"testing"
)

// TestCallPos checks that a host function sees the position of the call
// that runs it, in nested calls too, and the zero position from the host.
func TestCallPos(t *testing.T) {
	var got []token.Position
	env := NewEnv()
	env.Func("where", func(c *Call) error {
		got = append(got, c.Pos())
		return nil
	})
	src := "package p\nfunc f() {\n\twhere()\n\tg()\n}\nfunc g() {\n\t  where()\n}\n"
	prog, err := Compile("t.gs", []byte(src), env)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Func("f").Call(nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Filename != "t.gs" || got[0].Line != 3 || got[1].Line != 7 || got[1].Column <= got[0].Column {
		t.Fatalf("positions = %v", got)
	}
	c := &Call{}
	if p := c.Pos(); p.IsValid() {
		t.Errorf("a Call outside the VM has position %v", p)
	}
}
