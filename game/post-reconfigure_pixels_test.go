//go:build ebitentest

package game

import (
	"image/color"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/render"
)

// kageFill paints the whole picture in Params.
const kageFill = `//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return Params
}
`

// kageOnlyRed lets the red channel through, so it shows what ran before it.
const kageOnlyRed = `//kage:unit pixels

package main

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return vec4(imageSrc0At(src).r, 0, 0, 1)
}
`

// TestReconfigurePostPixels: every frame shows the old effects or the new
// ones, never the plain picture while a shader loads, and never a mix.
func TestReconfigurePostPixels(t *testing.T) {
	red, blue, green := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}, color.RGBA{G: 255, A: 255}
	files := fstest.MapFS{"old.kage": {Data: []byte(kageFill)}, "new.kage": {Data: []byte(kageFill)}, "red.kage": {Data: []byte(kageOnlyRed)}}
	e := New(Config{NoAudio: true, InlineAssets: true, Width: 16, Height: 16, Background: green, FS: files, Post: []PostEffect{
		{Name: "fill", Shader: "old.kage", Params: [4]float32{1, 0, 0, 1}},
	}})
	defer e.Close()
	screen := ebiten.NewImage(16, 16)
	frame := func() color.RGBA {
		t.Helper()
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		e.Draw(screen)
		return screen.At(8, 8).(color.RGBA)
	}
	frame()
	if got := frame(); got != red {
		t.Fatalf("the first effects show %v, want red", got)
	}
	change := func(when string, from, to color.RGBA, list []PostEffect) {
		t.Helper()
		if err := e.ReconfigurePost(list); err != nil {
			t.Fatal(err)
		}
		for i := range 10 {
			pending := e.PostPending()
			got := frame()
			want := to
			if pending && e.PostPending() {
				want = from
			}
			if got != want {
				t.Fatalf("%s, frame %d: %v, want %v", when, i, got, want)
			}
		}
		if e.PostPending() {
			t.Fatalf("%s: still waiting", when)
		}
	}
	fill := PostEffect{Name: "fill", Shader: "new.kage", Params: [4]float32{0, 0, 1, 1}}
	onlyRed := PostEffect{Name: "red", Shader: "red.kage"}
	bloom := PostEffect{Name: "bloom", Bloom: &render.BloomOptions{}}
	change("another shader", red, blue, []PostEffect{fill})
	change("one behind it", blue, color.RGBA{A: 255}, []PostEffect{fill, onlyRed})
	change("reordered", color.RGBA{A: 255}, blue, []PostEffect{onlyRed, fill})
	change("a bloom before it", blue, blue, []PostEffect{bloom, fill})
	change("none left", blue, green, nil)
}

// TestUpdatePostPixels: a value shows in the next frame.
func TestUpdatePostPixels(t *testing.T) {
	list := []PostEffect{{Name: "fill", Shader: "fill.kage", Params: [4]float32{1, 0, 0, 1}}}
	e := New(Config{NoAudio: true, InlineAssets: true, Width: 16, Height: 16, FS: fstest.MapFS{"fill.kage": {Data: []byte(kageFill)}}, Post: list})
	defer e.Close()
	for range 3 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	screen := ebiten.NewImage(16, 16)
	list[0].Params = [4]float32{0, 1, 0, 1}
	if err := e.UpdatePost(list); err != nil {
		t.Fatal(err)
	}
	e.Draw(screen)
	if got := screen.At(8, 8); got != (color.RGBA{G: 255, A: 255}) {
		t.Errorf("the next frame shows %v, want green", got)
	}
}
