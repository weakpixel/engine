package fieldpath

import (
	"reflect"
	"strings"
	"testing"
	"unsafe"
)

type inner struct {
	A int8
	B float32
}

type outer struct {
	X     int64
	In    inner
	P     *inner
	inner // embedded: not reachable by name
	hid   inner
}

func TestResolve(t *testing.T) {
	ot := reflect.TypeFor[outer]()
	var o outer
	base := uintptr(unsafe.Pointer(&o))
	tests := []struct {
		path    string
		wantOff uintptr
		want    reflect.Type
		err     string
	}{
		{path: "X", wantOff: uintptr(unsafe.Pointer(&o.X)) - base, want: reflect.TypeFor[int64]()},
		{path: "In.B", wantOff: uintptr(unsafe.Pointer(&o.In.B)) - base, want: reflect.TypeFor[float32]()},
		{path: "In", wantOff: uintptr(unsafe.Pointer(&o.In)) - base, want: reflect.TypeFor[inner]()},
		{path: "P.B", err: "P is a *fieldpath.inner, not a struct"},
		{path: "In.C", err: "inner has no field C"},
		{path: "hid", err: "outer has no field hid"},
		{path: "inner", err: "outer has no field inner"},
		{path: "A", err: "outer has no field A"}, // promoted through the embedded field
		{path: "", err: "empty path"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			f, err := Resolve(ot, tt.path)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil || f.Offset != tt.wantOff || f.Type != tt.want {
				t.Fatalf("Resolve = %+v, %v; want offset %d, %v", f, err, tt.wantOff, tt.want)
			}
		})
	}
	if _, err := Resolve(reflect.TypeFor[int](), "X"); err == nil {
		t.Error("Resolve on a non-struct type succeeded")
	}
}

func TestPointerAndAt(t *testing.T) {
	o := &outer{In: inner{B: 2}}
	f, err := Resolve(reflect.TypeFor[outer](), "In.B")
	if err != nil {
		t.Fatal(err)
	}
	var row any = o
	*At[float32](Pointer(row), f.Offset) = 7
	if o.In.B != 7 {
		t.Errorf("write through At: In.B = %v, want 7", o.In.B)
	}
	if Pointer(nil) != nil {
		t.Error("Pointer(nil) is not nil")
	}
	if got := testing.AllocsPerRun(100, func() { *At[float32](Pointer(row), f.Offset) += 1 }); got != 0 {
		t.Errorf("Pointer + At allocs = %v, want 0", got)
	}
}
