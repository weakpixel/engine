package goscript

import (
	"math"
	"testing"
	"unsafe"
)

func TestValueSize(t *testing.T) {
	// Two words: the size the whole design (registers, host calls) is
	// built around.
	if got := unsafe.Sizeof(Value{}); got != 16 {
		t.Fatalf("Sizeof(Value) = %d, want 16", got)
	}
}

func TestValueKindAndString(t *testing.T) {
	tests := []struct {
		name string
		v    Value
		kind Kind
		str  string
	}{
		{"zero", Value{}, KindNil, "nil"},
		{"nil", Nil(), KindNil, "nil"},
		{"true", Bool(true), KindBool, "true"},
		{"false", Bool(false), KindBool, "false"},
		{"int", Int(-42), KindInt, "-42"},
		{"max int", Int(math.MaxInt64), KindInt, "9223372036854775807"},
		{"float", Float(2.5), KindFloat, "2.5"},
		{"float int-valued", Float(3), KindFloat, "3"},
		{"string", String("hi"), KindString, "hi"},
		{"empty string", String(""), KindString, ""},
		{"builtin", builtinValue(builtinLen), KindFunc, "func len"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.v.Kind(); got != tt.kind {
				t.Errorf("Kind = %v, want %v", got, tt.kind)
			}
			if got := tt.v.String(); got != tt.str {
				t.Errorf("String = %q, want %q", got, tt.str)
			}
		})
	}
}

func TestValueAccessors(t *testing.T) {
	if b, ok := Bool(true).AsBool(); !b || !ok {
		t.Error("AsBool(true)")
	}
	if i, ok := Int(7).AsInt(); i != 7 || !ok {
		t.Error("AsInt(7)")
	}
	if f, ok := Float(1.5).AsFloat(); f != 1.5 || !ok {
		t.Error("AsFloat(1.5)")
	}
	if s, ok := String("x").AsString(); s != "x" || !ok {
		t.Error("AsString(x)")
	}
	if f, ok := Int(3).Number(); f != 3 || !ok {
		t.Error("Number(int)")
	}
	if !Nil().IsNil() || Int(0).IsNil() || String("").IsNil() {
		t.Error("IsNil")
	}

	// The wrong kind gives the zero value and false; no conversion.
	wrong := []Value{Nil(), Bool(true), Int(1), Float(1), String("1")}
	for _, v := range wrong {
		if _, ok := v.AsBool(); ok != (v.Kind() == KindBool) {
			t.Errorf("AsBool(%v) ok = %v", v, ok)
		}
		if i, ok := v.AsInt(); ok != (v.Kind() == KindInt) || (!ok && i != 0) {
			t.Errorf("AsInt(%v) = %v, %v", v, i, ok)
		}
		if f, ok := v.AsFloat(); ok != (v.Kind() == KindFloat) || (!ok && f != 0) {
			t.Errorf("AsFloat(%v) = %v, %v", v, f, ok)
		}
		if s, ok := v.AsString(); ok != (v.Kind() == KindString) || (!ok && s != "") {
			t.Errorf("AsString(%v) = %q, %v", v, s, ok)
		}
		isNum := v.Kind() == KindInt || v.Kind() == KindFloat
		if _, ok := v.Number(); ok != isNum {
			t.Errorf("Number(%v) ok = %v", v, ok)
		}
	}
}

func TestValueEqual(t *testing.T) {
	tests := []struct {
		a, b Value
		want bool
	}{
		{Nil(), Nil(), true},
		{Nil(), Int(0), false},
		{Bool(true), Bool(true), true},
		{Bool(true), Bool(false), false},
		{Int(1), Int(1), true},
		{Int(1), Float(1), true}, // numeric comparison across int and float
		{Int(1), Float(1.5), false},
		{Float(math.NaN()), Float(math.NaN()), false},
		{Float(0), Float(math.Copysign(0, -1)), true},
		{String("ab"), String("a" + string('b')), true},
		{String(""), String(""), true},
		{String("a"), String("b"), false},
		{String("1"), Int(1), false},
		{Bool(false), Int(0), false},
	}
	for _, tt := range tests {
		if got := Equal(tt.a, tt.b); got != tt.want {
			t.Errorf("Equal(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
		if got := Equal(tt.b, tt.a); got != tt.want {
			t.Errorf("Equal(%v, %v) = %v, want %v (swapped)", tt.b, tt.a, got, tt.want)
		}
	}
}

func TestKindString(t *testing.T) {
	if KindFloat.String() != "float" || Kind(200).String() != "Kind(200)" {
		t.Error("Kind.String")
	}
}
