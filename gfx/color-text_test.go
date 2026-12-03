package gfx_test

import (
	"encoding/json"
	"testing"

	"github.com/weakpixel/engine/gfx"
)

func TestColorText(t *testing.T) {
	tests := []struct {
		in   string
		want gfx.Color
		bad  bool
	}{
		{in: "#11223344", want: 0x11223344},
		{in: "#AABBCCDD", want: 0xaabbccdd},
		{in: "#ff8000", want: 0xff8000ff},
		{in: "#00000000", want: 0},
		{in: "#ffffff00", want: 0xffffff00},
		{in: "", bad: true},
		{in: "11223344", bad: true},
		{in: "#1122", bad: true},
		{in: "#1122334", bad: true},
		{in: "#11223g44", bad: true},
		{in: "#+1223344", bad: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			c, err := gfx.ParseColor(tc.in)
			if tc.bad {
				if err == nil {
					t.Fatalf("ParseColor(%q) = %v, want an error", tc.in, c)
				}
				return
			}
			if err != nil || c != tc.want {
				t.Fatalf("ParseColor(%q) = %#x, %v; want %#x", tc.in, uint32(c), err, uint32(tc.want))
			}
		})
	}
}

func TestColorJSON(t *testing.T) {
	type comp struct {
		Tint  gfx.Color
		Ramp  []gfx.Color
		Maybe *gfx.Color
	}
	red := gfx.RGBA(255, 0, 0, 255)
	in := comp{Tint: 0, Ramp: []gfx.Color{red, 0x00ff0080}, Maybe: &red}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"Tint":"#00000000","Ramp":["#ff0000ff","#00ff0080"],"Maybe":"#ff0000ff"}`
	if string(data) != want {
		t.Fatalf("Marshal = %s, want %s", data, want)
	}
	var out comp
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Tint != 0 || out.Ramp[1] != 0x00ff0080 || *out.Maybe != red {
		t.Fatalf("round trip = %+v", out)
	}
	if err := json.Unmarshal([]byte(`{"Tint":4294967295}`), &out); err == nil {
		t.Fatal("a number decoded as a color; want an error")
	}
	if gfx.Color(0xff8000ff).String() != "#ff8000ff" {
		t.Fatal("String")
	}
}
