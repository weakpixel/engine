package goscript

import "testing"

const structModule = `
type Tally struct {
	n int
}

func (c *Tally) Add(k int) { c.n += k }
func (c *Tally) Get() int  { return c.n }

// Peek has a value receiver: it works on a copy.
func (c Tally) Bump() int { c.n += 100; return c.n }

type lower struct{ x int }

func (l *lower) X() int { return l.x }
`

func TestModuleNewStructAndMethod(t *testing.T) {
	m := load(t, structModule, nil)

	call := func(recv Value, method string, args ...Value) int64 {
		t.Helper()
		f := m.Method(recvType(method), method)
		if f == nil {
			t.Fatalf("no method %s", method)
		}
		res := make([]Value, 2)
		n, err := f.Call(append([]Value{recv}, args...), res)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if n == 0 {
			return 0
		}
		v, _ := res[0].AsInt()
		return v
	}

	a, ok := m.NewStruct("Tally")
	if !ok {
		t.Fatal("NewStruct(Tally) = false")
	}
	b, _ := m.NewStruct("Tally")
	call(a, "Add", Int(5))
	call(a, "Add", Int(2))
	if got := call(a, "Get"); got != 7 {
		t.Errorf("a.Get() = %d, want 7", got)
	}
	if got := call(b, "Get"); got != 0 {
		t.Errorf("b.Get() = %d, want 0: two values share fields", got)
	}
	if got := call(a, "Bump"); got != 107 {
		t.Errorf("a.Bump() = %d, want 107", got)
	}
	if got := call(a, "Get"); got != 7 {
		t.Errorf("a.Get() after a value receiver = %d, want 7", got)
	}

	t.Run("unexported type", func(t *testing.T) {
		l, ok := m.NewStruct("lower")
		if !ok || m.Method("lower", "X") == nil {
			t.Fatalf("lower: NewStruct %v, Method %v", ok, m.Method("lower", "X"))
		}
		_ = l
	})
	t.Run("missing", func(t *testing.T) {
		if _, ok := m.NewStruct("Nope"); ok {
			t.Error("NewStruct(Nope) = true")
		}
		if m.Method("Nope", "Add") != nil {
			t.Error("Method of a missing type is not nil")
		}
		if m.Method("Tally", "Nope") != nil {
			t.Error("Method(Tally, Nope) is not nil")
		}
		if m.Method("Tally", "n") != nil {
			t.Error("a field is not a method")
		}
	})
}

// recvType names the struct the test methods belong to.
func recvType(string) string { return "Tally" }
