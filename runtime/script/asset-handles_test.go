package script

import (
	"fmt"
	"strings"
	"testing"

	"github.com/weakpixel/engine/goscript"
)

func TestHandleFields(t *testing.T) {
	te := newTestEngine(t, map[string]string{"a.gs": "var X = 1\n"})
	h := Load(te.e.Assets().NewScope("t"), "a.gs")
	a := te.w.NewEntity(Behavior{File: h})
	b := te.w.NewEntity(Behavior{})
	m := te.load(t, `
func read(e) { return e.Script.File }
func copy(a, b) { b.Script.File = a.Script.File }
func same(a, b) { return a.Script.File == b.Script.File, b.Script.File == nil }
func clear(e) { e.Script.File = nil }
func wrong(e) { e.Script.File = vec2(1, 2) }
`)
	ea, eb := te.entity(a), te.entity(b)
	for _, tc := range []struct {
		name, fn string
		args     []goscript.Value
		want     string
	}{
		{"zero reads nil", "same", []goscript.Value{ea, eb}, "false true"},
		{"read", "read", []goscript.Value{ea}, fmt.Sprintf("Script(%d)", h.Ref.Index())},
		{"assign", "copy", []goscript.Value{ea, eb}, ""},
		{"equal after assign", "same", []goscript.Value{ea, eb}, "true false"},
		{"nil clears", "clear", []goscript.Value{eb}, ""},
		{"cleared", "same", []goscript.Value{ea, eb}, "false true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := te.call(t, m, tc.fn, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			if got := format(res); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	if got := te.w.GetCompOrNil(b, CID_Behavior).(*Behavior).File; !got.IsZero() {
		t.Errorf("cleared handle %v", got)
	}
	if _, err := te.call(t, m, "wrong", ea); err == nil || !strings.Contains(err.Error(), "cannot use Vec2 as Script in field comp.Script.File") {
		t.Fatalf("wrong type: %v", err)
	}
}
