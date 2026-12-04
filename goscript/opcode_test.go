package goscript

import "testing"

func TestOpcodeRoundTrip(t *testing.T) {
	for _, tt := range []struct{ a, b, c int }{{0, 0, 0}, {1, 2, 3}, {127, 255, 254}, {255, 128, 0}} {
		i := abc(opAdd, tt.a, tt.b, tt.c)
		if i.op() != opAdd || i.a() != tt.a || i.b() != tt.b || i.c() != tt.c {
			t.Errorf("abc(%v) decodes to %v %d %d %d", tt, i.op(), i.a(), i.b(), i.c())
		}
	}
	for _, bx := range []int{0, 1, 300, maxBx} {
		if i := abx(opLoadK, 9, bx); i.op() != opLoadK || i.a() != 9 || i.bx() != bx {
			t.Errorf("abx(%d) decodes to %d", bx, i.bx())
		}
	}
	for _, sbx := range []int{0, 1, -1, maxSBx, -maxSBx - 1} {
		if i := asbx(opJmp, 3, sbx); i.op() != opJmp || i.a() != 3 || i.sbx() != sbx {
			t.Errorf("asbx(%d) decodes to %d", sbx, i.sbx())
		}
	}
	if opReturn.String() != "RETURN" || opcode(250).String() != "OP(250)" {
		t.Error("opcode names")
	}
}

func TestPackPos(t *testing.T) {
	for _, tt := range []struct{ line, col, wantLine, wantCol int }{
		{1, 1, 1, 1},
		{12345, 80, 12345, 80},
		{1 << 21, 5000, 1<<20 - 1, 1<<12 - 1}, // clamped
	} {
		if l, c := unpackPos(packPos(tt.line, tt.col)); l != tt.wantLine || c != tt.wantCol {
			t.Errorf("packPos(%d, %d) -> %d:%d", tt.line, tt.col, l, c)
		}
	}
}

func TestCompileLimits(t *testing.T) {
	// 130 locals exceed the 128 registers of a frame.
	src := "func f() {\n"
	for i := range 130 {
		src += "\tvar v" + itoa(i) + " = " + itoa(i) + "\n\t_ = v" + itoa(i) + "\n"
	}
	src += "}"
	if err := compileErr(src); err == "" || !contains(err, "needs more than 128 registers") {
		t.Fatalf("error = %q", err)
	}
}
