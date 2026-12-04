package goscript

import (
	"strings"
	"testing"
	"unsafe"
)

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panic %v does not contain %q", r, want)
		}
	}()
	f()
}

// load compiles src as t.gs and loads it into a new VM writing print
// output to out (nil: discard).
func load(t *testing.T, src string, out *strings.Builder) *Module {
	t.Helper()
	prog, err := Compile("t.gs", []byte(src), testEnv)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	opts := Options{}
	if out != nil {
		opts.Output = out
	}
	m, err := New(opts).Load(prog)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return m
}

// call calls the script function name and returns its results.
func call(t *testing.T, m *Module, name string, args ...Value) ([]Value, error) {
	t.Helper()
	f := m.Func(name)
	if f == nil {
		t.Fatalf("no func %s", name)
	}
	res := make([]Value, 8)
	n, err := f.Call(args, res)
	return res[:n], err
}

// formatValues joins values with spaces, strings quoted so "1" and 1
// differ.
func formatValues(vs []Value) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		if v.Kind() == KindString {
			parts[i] = `"` + v.str() + `"`
		} else {
			parts[i] = v.String()
		}
	}
	return strings.Join(parts, " ")
}

// compileErr compiles src and returns its error text ("" on success).
func compileErr(src string) string {
	_, err := Compile("t.gs", []byte(src), testEnv)
	if err == nil {
		return ""
	}
	return err.Error()
}

func itoa(i int) string { return Int(int64(i)).String() }

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func unsafePointer[T any](p *T) unsafe.Pointer { return unsafe.Pointer(p) }
