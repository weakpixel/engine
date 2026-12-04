package goscript

import (
	"errors"
	"strings"
	"testing"
)

// TestCompileErrors covers parsing, the syntax check and name resolution:
// each source must fail with a message containing want, at the original
// file's position (the loader's package clause does not shift lines).
func TestCompileErrors(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		// Parsing: positions point into the script as written.
		{"parse error", "func f() {\n\tx := \n}", "t.gs:3:1: goscript: expected operand"},
		{"package clause", "package main", "t.gs:1:1: goscript: expected declaration"},

		// The syntax check: one case per unsupported construct.
		{"import", `import "fmt"`, "t.gs:1:1: goscript: import is not supported"},
		{"type decl", "type T int", "type declarations are not supported yet"},
		{"local type decl", "func f() { type T int }", "type declarations are not supported yet"},
		{"method", "func (t T) m() {}", "methods are not supported yet"},
		{"generics", "func f[T any](x T) {}", "generics are not supported"},
		{"variadic", "func f(xs ...int) {}", "variadic parameters are not supported yet"},
		{"bad annotation", "func f(x []int) {}", "unsupported type annotation"},
		{"bad var annotation", "var x map[string]int", "unsupported type annotation"},
		{"no body", "func f()", "function f has no body"},
		{"go", "func f() { go f() }", "go statements are not supported"},
		{"defer", "func f() { defer f() }", "defer is not supported"},
		{"select", "func f() { select {} }", "channels are not supported"},
		{"send", "func f(c) { c <- 1 }", "channels are not supported"},
		{"receive", "func f(c) { x := <-c; _ = x }", "channels are not supported"},
		{"type switch", "func f(x) { switch x.(type) {} }", "type switches are not supported"},
		{"goto", "func f() { L: goto L }", "goto is not supported"},
		{"fallthrough", "func f(x) { switch x { case 1: fallthrough; case 2: } }", "fallthrough is not supported"},
		{"range value", "func f() { for i, v := range 3 { _, _ = i, v } }", "only one iteration variable"},
		{"func literal", "func f() { g := func() {}; _ = g }", "function literals are not supported yet"},
		{"composite literal", "var x = list{1}", "composite literals"},
		{"index", "func f(x) { return x[0] }", "indexing is not supported yet"},
		{"slice", "func f(x) { return x[1:] }", "indexing is not supported yet"},
		{"selector", "func f(x) { return x.y }", "selectors (a.b) are not supported yet"},
		{"star", "func f(x) { return *x }", "pointers are not supported"},
		{"address", "func f(x) { return &x }", "pointers are not supported"},
		{"type assertion", "func f(x) { return x.(int) }", "type assertions are not supported"},
		{"spread call", "func f(x) { f(x...) }", "... is not supported yet"},
		{"imaginary", "var x = 1i", "complex numbers are not supported"},
		{"type expression", "func f() { return []int(nil) }", "type expressions are not supported here"},

		// Resolution and the compiler's checks.
		{"undefined", "func f() { return y }", "t.gs:1:19: goscript: undefined: y"},
		{"undefined assign", "func f() { y = 1 }", "undefined: y"},
		{"redeclared global", "var a = 1\nfunc a() {}", "t.gs:2:6: goscript: a redeclared in this block"},
		{"redeclared local", "func f() { var a = 1; var a = 2; _ = a }", "a redeclared in this block"},
		{"no new variables", "func f() { a := 1; a := 2; _ = a }", "no new variables on left side of :="},
		{"assign to const", "const c = 1\nfunc f() { c = 2 }", "cannot assign to c"},
		{"assign to func", "func g() {}\nfunc f() { g = 2 }", "cannot assign to g"},
		{"blank as value", "func f() { return _ }", "cannot use _ as value"},
		{"init param", "func init(x) {}", "func init must have no parameters"},
		{"var named init", "var init = 1", "cannot declare init"},
		{"unused expression", "func f(x) { x + 1 }", "x + 1 is not used"},
		{"assignment mismatch", "func f() { a, b := 1, 2, 3; _, _ = a, b }", "assignment mismatch: 2 variables but 3 values"},
		{"too many args", "func f() { f(" + strings.Repeat("1, ", 260) + "1) }", "too many arguments"},

		// Constants follow Go's rules for untyped constants.
		{"const div zero", "const c = 1 / 0", "division by zero"},
		{"const overflow", "var x = 1 << 63", "constant 9223372036854775808 overflows int"},
		{"const huge shift", "const c = 1 << 2000", "invalid shift count"},
		{"const float mod", "const c = 1.5 % 2", "operator % not defined on float"},
		{"const mismatch", `const c = "a" + 1`, "operator + not defined on string and int"},
		{"const compare", `const c = "a" < 1`, "cannot compare string < int"},
		{"const bool order", "const c = true < false", "cannot compare bool < bool"},
		{"const not", "const c = !1", "operator ! not defined on int"},
		{"const cycle", "const a = b\nconst b = a", "initialization cycle: constant"},
		{"not constant", "var v = 1\nconst c = v", "v is not a constant"},
		{"const count", "const a, b = 1", "const declaration needs 2 values, has 1"},

		// Initialization order of top-level vars.
		{"var self cycle", "var a = a + 1", "initialization cycle: a refers to itself"},
		{"var cycle through func", "var a = f()\nfunc f() { return a }", "initialization cycle: a refers to itself"},
		{"var mutual cycle", "var a = b\nvar b = a", "initialization cycle"},

		// Labels, break and continue.
		{"break outside", "func f() { break }", "break is not in a loop or switch"},
		{"continue outside", "func f() { continue }", "continue is not in a loop"},
		{"continue in switch", "func f(x) { switch x { case 1: continue } }", "continue is not in a loop"},
		{"unknown label", "func f() { for { break L } }", "invalid break label L"},
		{"continue switch label", "func f(x) { for { L: switch x { case 1: continue L } } }", "invalid continue label L"},
		{"label on if", "func f(x) { L: if x { } }", "label L must label a for or switch statement"},
		{"unused label", "func f() { L: for { break } }", "label L defined and not used"},
		{"multiple defaults", "func f(x) { switch x { default: ; default: } }", "multiple defaults in switch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compileErr(tt.src)
			if !strings.Contains(got, tt.want) {
				t.Fatalf("error = %q\nwant it to contain %q", got, tt.want)
			}
		})
	}
}

func TestCompileErrorsCollected(t *testing.T) {
	// Every problem is reported, not only the first, each as an *Error.
	// The syntax check runs first; when it fails, compiling is skipped
	// (it would only report the same constructs again).
	for src, wants := range map[string][]string{
		"func f() { go f(); defer f() }":             {"go statements", "defer"},
		"func g() { return x + y }\nconst c = 1 / 0": {"undefined: x", "undefined: y", "division by zero"},
	} {
		_, err := Compile("t.gs", []byte(src))
		if err == nil {
			t.Fatalf("%s: no error", src)
		}
		for _, want := range wants {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q misses %q", err, want)
			}
		}
	}
	_, err := Compile("t.gs", []byte("func f() { go f() }"))
	var e *Error
	if !errors.As(err, &e) || e.Pos.Filename != "t.gs" {
		t.Errorf("errors.As(*Error) = %v, %+v", e, e)
	}
}

func TestCompileErrorDeduplicated(t *testing.T) {
	// The repeated const spec evaluates the failing expression twice; it
	// is reported once.
	err := compileErr("const (\n\ta = 1 / 0\n\tb\n)\nvar x, y = a, b")
	if n := strings.Count(err, "division by zero"); n != 1 {
		t.Fatalf("reported %d times: %s", n, err)
	}
}

func TestCompileNameWithColon(t *testing.T) {
	// A colon in the name would break the //line directive; it is
	// replaced so positions still work.
	_, err := Compile("c:/x.gs", []byte("func f() { return y }"))
	if err == nil || !strings.Contains(err.Error(), "c_/x.gs:1:19") {
		t.Fatalf("error = %v", err)
	}
}
