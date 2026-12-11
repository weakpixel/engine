package goscript

import (
	"errors"
	"strings"
	"testing"
)

// fieldPath is the test value of a selector on a type: the path it names.
type fieldPath struct{ path string }

var (
	pathType  = &Type{Name: "Path"}
	shapeType = &Type{Name: "geo.Shape"}
	plainType = &Type{Name: "geo.Plain", Fields: map[string]Field{"A": {}}}
)

func init() {
	get := func(*VM, Value) (Value, error) { return Value{}, nil }
	shapeType.Fields = map[string]Field{"Inner": {Get: get}, "Size": {Get: get}}
	pathType.Fields = map[string]Field{"Path": {Get: func(_ *VM, v Value) (Value, error) {
		p, _ := HostPointer[fieldPath](pathType, v)
		return String(p.path), nil
	}}}
	pathType.Select = func(_ *VM, v Value, name string) (Value, error) {
		p, _ := HostPointer[fieldPath](pathType, v)
		if name == "Bad" {
			return Value{}, errors.New("Path has no step Bad")
		}
		return HostValue(pathType, &fieldPath{p.path + "." + name}), nil
	}
	shapeType.TypeSelect = func(_ *VM, name string) (Value, error) {
		return HostValue(pathType, &fieldPath{"Shape." + name}), nil
	}
}

func selectEnv() *Env {
	env := NewEnv()
	env.Type(shapeType)
	env.Type(plainType)
	env.Type(pathType)
	// Bad is a field of some type, so the compiler accepts p.Bad.
	env.Type(&Type{Name: "geo.Other", Fields: map[string]Field{"Bad": {}, "X": {}}})
	return env
}

// A selector on a type value goes to TypeSelect; a name that is not in a
// host value's Fields goes to Select.
func TestTypeSelectAndSelect(t *testing.T) {
	env := selectEnv()
	tests := []struct {
		name, body, want, err string
	}{
		{name: "type field", body: "return geo.Shape.Size.Path", want: "Shape.Size"},
		{name: "path through Select", body: "return geo.Shape.Inner.X.Path", want: "Shape.Inner.X"},
		{name: "kept in a variable", body: "p := geo.Shape.Inner\nreturn p.X.Path", want: "Shape.Inner.X"},
		{name: "Select error", body: "return geo.Shape.Inner.Bad", err: "Path has no step Bad"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog, err := Compile("t.gs", script("t.gs", "func f() {\n"+tt.body+"\n}"), env)
			if err != nil {
				t.Fatal(err)
			}
			m, err := New(Options{}).Load(prog)
			if err != nil {
				t.Fatal(err)
			}
			var res [1]Value
			_, err = m.Func("f").Call(nil, res[:])
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil || res[0].String() != tt.want {
				t.Fatalf("f() = %v, %v; want %q", res[0], err, tt.want)
			}
		})
	}
}

func TestTypeSelectCompileErrors(t *testing.T) {
	env := selectEnv()
	tests := []struct{ src, want string }{
		{"func f() { return geo.Shape.Nope }", "type geo.Shape has no field Nope"},
		{"func f() { return geo.Shape.X }", "type geo.Shape has no field X"},
		{"func f() { return geo.Plain.A }", "type geo.Plain has no field A"},
	}
	for _, tt := range tests {
		_, err := Compile("t.gs", script("t.gs", tt.src), env)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q", tt.src, err, tt.want)
		}
	}
}
