//go:build ebitentest

package render

import (
	"image"
	"image/color"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/gfx"
)

// stripes loads two 4x4 images: back is a red, green, blue and white column,
// front a yellow column and three transparent ones.
func stripes(t *testing.T) (r *Renderer, back, front gfx.SpriteHandle) {
	t.Helper()
	cols := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	a, b := image.NewRGBA(image.Rect(0, 0, 4, 4)), image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x, c := range cols {
			a.SetRGBA(x, y, c)
		}
		b.SetRGBA(0, y, color.RGBA{255, 255, 0, 255})
	}
	e := newAssetEnv(t, fstest.MapFS{"a.png": {Data: encodePNG(t, a)}, "b.png": {Data: encodePNG(t, b)}}, 0)
	sc := e.srv.NewScope("panel")
	back, front = LoadSprite(sc, "a.png"), LoadSprite(sc, "b.png")
	e.settle(sc)
	return NewRenderer(StoresOf(e.srv)), back, front
}

// rowOf draws one panel and returns the colors of row y as letters, "." for
// none.
func rowOf(t *testing.T, r *Renderer, it Item, p Panel, y int, alpha float64) string {
	t.Helper()
	dst := newTarget(16, 12)
	var q Queue
	q.PushPanel(it, p)
	q.Sort(nil, r.stores.Sprites)
	r.Draw(dst, &q, &Camera{}, alpha)
	names := map[color.RGBA]byte{{255, 0, 0, 255}: 'r', {0, 255, 0, 255}: 'g', {0, 0, 255, 255}: 'b',
		{255, 255, 255, 255}: 'w', {255, 255, 0, 255}: 'y', {}: '.'}
	row := make([]byte, 16)
	for x := range row {
		n, ok := names[dst.At(x, y).(color.RGBA)]
		if !ok {
			n = '?'
		}
		row[x] = n
	}
	return string(row)
}

func TestDrawPanel(t *testing.T) {
	r, back, front := stripes(t)
	all := gfx.Rect{Max: gfx.Vec2{X: 16, Y: 12}}
	item := Item{Space: ScreenSpace, Sprite: back, Pos: gfx.Vec2{X: 2, Y: 2}, Size: gfx.Vec2{X: 10, Y: 6}, Scale: gfx.Vec2{X: 1, Y: 1}}
	img := func(id gfx.SpriteHandle, x float32, repeat bool) PanelImage {
		return PanelImage{Sprite: id, Offset: gfx.Vec2{X: x}, PrevOffset: gfx.Vec2{X: x}, RepeatX: repeat, RepeatY: repeat}
	}
	one := func(i PanelImage) Panel { return Panel{Clip: all, Images: [4]PanelImage{i}} }
	for _, tt := range []struct {
		name  string
		item  func(*Item)
		panel Panel
		y     int
		alpha float64
		want  string
	}{
		{"once", nil, one(img(back, 1, false)), 3, 1, "...rgbw........."},
		{"cropped on the left", nil, one(img(back, -2, false)), 3, 1, "..bw............"},
		{"repeated and cropped", nil, one(img(back, 0, true)), 3, 1, "..rgbwrgbwrg...."},
		{"repeated from inside", nil, one(img(back, 3, true)), 3, 1, "..gbwrgbwrgb...."},
		{"no gap between pixels", nil, one(img(back, 100, true)), 7, 1, "..rgbwrgbwrg...."},
		{"above the frame", nil, one(img(back, 0, true)), 1, 1, "................"},
		{"below the frame", nil, one(img(back, 0, true)), 8, 1, "................"},
		{"clip", nil, Panel{Clip: gfx.Rect{Min: gfx.Vec2{X: 5}, Max: gfx.Vec2{X: 8, Y: 12}}, Images: [4]PanelImage{img(back, 0, true)}}, 3, 1, ".....wrg........"},
		{"front over back", nil, Panel{Clip: all, Images: [4]PanelImage{img(back, 0, true), {}, img(front, 1, true)}}, 3, 1, "..rybwrybwry...."},
		{"between two ticks", nil, one(PanelImage{Sprite: back, Offset: gfx.Vec2{X: 2}, PrevOffset: gfx.Vec2{X: 0}, RepeatX: true}), 3, 0.5, "..wrgbwrgbwr...."},
		{"scaled", func(it *Item) { it.Scale = gfx.Vec2{X: 2, Y: 1} }, one(img(back, 1, false)), 3, 1, "....rrggbbww...."},
		{"pivot", func(it *Item) { it.Origin = gfx.Vec2{X: 0.5}; it.Pos.X = 7 }, one(img(back, 0, false)), 3, 1, "..rgbw.........."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			it := item
			if tt.item != nil {
				tt.item(&it)
			}
			if got := rowOf(t, r, it, tt.panel, tt.y, tt.alpha); got != tt.want {
				t.Errorf("row %d = %s, want %s", tt.y, got, tt.want)
			}
		})
	}
}

// TestDrawPanelNoGaps: a repeated image covers the whole frame wherever a
// scroll has moved it, also between pixels.
func TestDrawPanelNoGaps(t *testing.T) {
	r, back, _ := stripes(t)
	it := Item{Space: ScreenSpace, Sprite: back, Pos: gfx.Vec2{X: 2, Y: 2}, Size: gfx.Vec2{X: 10, Y: 6}, Scale: gfx.Vec2{X: 1, Y: 1}}
	for i := range 64 {
		at := gfx.Vec2{X: float32(i) / 13, Y: float32(i) / 7}
		p := Panel{Clip: gfx.Rect{Max: gfx.Vec2{X: 16, Y: 12}}, Images: [4]PanelImage{{Sprite: back, Offset: at, PrevOffset: at, RepeatX: true, RepeatY: true}}}
		for y := 2; y < 8; y++ {
			row := rowOf(t, r, it, p, y, 1)
			for x := range 16 {
				if in := x >= 2 && x < 12; in != (row[x] != '.') {
					t.Fatalf("offset %v, row %d = %s", at, y, row)
				}
			}
		}
	}
}

// TestDrawPanelAtlasFrame: a frame of an atlas repeats without a pixel of the
// frame beside it, also between pixels.
func TestDrawPanelAtlasFrame(t *testing.T) {
	sheet := image.NewRGBA(image.Rect(0, 0, 12, 4))
	for y := range 4 {
		for x := range 12 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 4 && x < 8 {
				c = color.RGBA{0, 255, 0, 255} // the frame in the middle
			}
			sheet.SetRGBA(x, y, c)
		}
	}
	e := newAssetEnv(t, fstest.MapFS{
		"s.tsj": textFile(`{"image":"s.png","tilewidth":4,"tileheight":4,"columns":3,"tilecount":3}`),
		"s.png": {Data: encodePNG(t, sheet)},
	}, 0)
	sc := e.srv.NewScope("panel")
	mid := LoadSprite(sc, "s.tsj#1")
	e.settle(sc)
	r := NewRenderer(StoresOf(e.srv))
	it := Item{Space: ScreenSpace, Sprite: mid, Pos: gfx.Vec2{X: 2, Y: 2}, Size: gfx.Vec2{X: 10, Y: 6}, Scale: gfx.Vec2{X: 1, Y: 1}}
	for i := range 40 {
		at := gfx.Vec2{X: float32(i) / 9}
		p := Panel{Clip: gfx.Rect{Max: gfx.Vec2{X: 16, Y: 12}}, Images: [4]PanelImage{{Sprite: mid, Offset: at, PrevOffset: at, RepeatX: true, RepeatY: true}}}
		if got := rowOf(t, r, it, p, 4, 1); got != "..gggggggggg...." {
			t.Fatalf("offset %v: %s", at, got)
		}
	}
}

// TestDrawPanelShader: a shader gets the frame as one picture, and what it
// paints stays inside the frame and the clip.
func TestDrawPanelShader(t *testing.T) {
	e := newKindsEnv(t)
	img := PanelImage{Sprite: e.panel, RepeatX: true, RepeatY: true}
	base := Item{Space: ScreenSpace, Sprite: e.panel, Pos: gfx.Vec2{X: 10, Y: 12}, Size: gfx.Vec2{X: 20, Y: 14}, Scale: gfx.Vec2{X: 1, Y: 1}}
	draw := func(it Item, p Panel) *image.RGBA {
		dst := newTarget(64, 64)
		var q Queue
		q.PushPanel(it, p)
		e.r.Draw(dst, &q, &Camera{}, 1)
		out := image.NewRGBA(dst.Bounds())
		dst.ReadPixels(out.Pix)
		return out
	}
	for _, tt := range []struct {
		name string
		item func(*Item)
		clip gfx.Rect
	}{
		{"whole", func(*Item) {}, gfx.Rect{Max: gfx.Vec2{X: 64, Y: 64}}},
		{"clipped", func(*Item) {}, gfx.Rect{Min: gfx.Vec2{X: 13, Y: 15}, Max: gfx.Vec2{X: 24, Y: 20}}},
		{"scaled and clipped", func(it *Item) { it.Scale = gfx.Vec2{X: 2, Y: 2} }, gfx.Rect{Min: gfx.Vec2{X: 14}, Max: gfx.Vec2{X: 40, Y: 30}}},
		{"pivot", func(it *Item) { it.Origin = gfx.Vec2{X: 0.5, Y: 0.5}; it.Pos = gfx.Vec2{X: 30, Y: 30} }, gfx.Rect{Max: gfx.Vec2{X: 64, Y: 64}}},
		{"tinted", func(it *Item) { it.Color = gfx.RGBA(255, 128, 0, 255) }, gfx.Rect{Max: gfx.Vec2{X: 64, Y: 64}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			it := base
			tt.item(&it)
			p := Panel{Clip: tt.clip, Images: [4]PanelImage{img}}
			plain := draw(it, p)
			it.Shader = e.pass
			samePixels(t, draw(it, p), plain, 0)

			// A shader that paints every pixel it runs for covers exactly
			// what the images cover: the frame inside the clip.
			it.Shader = e.fill
			filled := draw(it, p)
			for y := range 64 {
				for x := range 64 {
					if got, want := filled.RGBAAt(x, y).A != 0, plain.RGBAAt(x, y).A != 0; got != want {
						t.Fatalf("pixel (%d,%d) painted = %v, want %v", x, y, got, want)
					}
				}
			}
		})
	}
}

// TestDrawPanelShaderFadesAsOne: with a shader, a half-transparent tint does
// not let the back image show through the front one.
func TestDrawPanelShaderFadesAsOne(t *testing.T) {
	e := newKindsEnv(t)
	it := Item{Space: ScreenSpace, Sprite: e.panel, Pos: gfx.Vec2{X: 10, Y: 10}, Size: gfx.Vec2{X: 6, Y: 6}, Scale: gfx.Vec2{X: 1, Y: 1},
		Color: gfx.RGBA(255, 255, 255, 128), Shader: e.pass}
	dst := newTarget(64, 64)
	var q Queue
	p := Panel{Clip: gfx.Rect{Max: gfx.Vec2{X: 64, Y: 64}}, Images: [4]PanelImage{{Sprite: e.panel}, {Sprite: e.panel}}}
	q.PushPanel(it, p)
	e.r.Draw(dst, &q, &Camera{}, 1)
	if a := dst.At(12, 13).(color.RGBA).A; a != 128 {
		t.Errorf("alpha of two images over each other = %d, want 128", a)
	}
}
