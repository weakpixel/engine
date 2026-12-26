package render

import (
	"image/color"
	"math"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
)

func TestClearColor(t *testing.T) {
	tests := []struct {
		name string
		c    gfx.Color
		want color.RGBA
	}{
		{"opaque", gfx.RGBA(40, 40, 70, 255), color.RGBA{R: 40, G: 40, B: 70, A: 255}},
		{"half transparent", gfx.RGBA(200, 100, 0, 128), color.RGBA{R: 100, G: 50, A: 128}},
		{"transparent white", gfx.RGBA(255, 255, 255, 0), color.RGBA{}},
		{"zero", 0, color.RGBA{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClearColor(tt.c); got != tt.want {
				t.Errorf("ClearColor(%08x) = %v, want %v", uint32(tt.c), got, tt.want)
			}
		})
	}
}

func TestGroupConfig(t *testing.T) {
	var c GroupConfig
	a := c.Add(GroupOptions{From: 5, To: 6})
	b := c.Add(GroupOptions{From: -2, To: 0, Blend: BlendMultiply})
	one := c.Add(GroupOptions{From: 3, To: 3})
	if c.Len() != 3 || c.Options(b).Blend != BlendMultiply || c.Options(one).From != 3 {
		t.Fatalf("groups = %+v", c.groups)
	}
	if want := []GroupID{b, one, a}; !slices.Equal(c.order, want) {
		t.Fatalf("order = %v, want %v (by From)", c.order, want)
	}

	// Set may keep or move a group's own range; order follows From.
	c.Set(a, GroupOptions{From: 5, To: 6, Params: [4]float32{1}})
	c.Set(b, GroupOptions{From: 8, To: 9})
	if want := []GroupID{one, a, b}; !slices.Equal(c.order, want) {
		t.Fatalf("order after Set = %v, want %v", c.order, want)
	}
	if c.Options(a).Params[0] != 1 {
		t.Fatal("Set did not store Params")
	}

	mustPanic(t, "render: group From > To", func() { c.Add(GroupOptions{From: 2, To: 1}) })
	mustPanic(t, "render: group layers overlap", func() { c.Add(GroupOptions{From: 6, To: 7}) })
	mustPanic(t, "render: group layers overlap", func() { c.Set(one, GroupOptions{From: 0, To: 5}) })
	mustPanic(t, "render: unknown group", func() { c.Options(GroupID(7)) })
	mustPanic(t, "render: unknown group", func() { c.Set(-1, GroupOptions{}) })

	var nilConfig *GroupConfig
	if nilConfig.Len() != 0 {
		t.Fatal("nil GroupConfig has groups")
	}
}

func TestGroupSetParamsNoAllocs(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	var c GroupConfig
	id := c.Add(GroupOptions{From: 1, To: 2, Clear: color.RGBA{40, 40, 40, 255}})
	opts := c.Options(id)
	if n := testing.AllocsPerRun(100, func() {
		opts.Params[0] += 0.1
		opts.Clear.R++
		c.Set(id, opts)
	}); n != 0 {
		t.Fatalf("allocs per Set = %v, want 0", n)
	}
}

// groupScene is a queue with one 4x4 sprite in each of layers 0, 1, 2 and 5.
func groupScene(t testing.TB) (*Renderer, *Queue) {
	r, id := testRenderer(t)
	var q Queue
	for i, layer := range []int16{0, 1, 2, 5} {
		it := q.Sprite(layer, id, gfx.Vec2{X: float32(i * 4)}, gfx.Vec2{X: float32(i * 4)})
		it.Space, it.Origin = ScreenSpace, topLeft
	}
	q.Sort(nil, r.stores.Sprites)
	return r, &q
}

// TestDrawGroupsStats checks which groups are composited: those with items,
// and empty ones whose Clear color shows.
func TestDrawGroupsStats(t *testing.T) {
	r, q := groupScene(t)
	var g GroupConfig
	g.Add(GroupOptions{From: 1, To: 2})                                     // items in 1 and 2
	g.Add(GroupOptions{From: 3, To: 4, Clear: color.RGBA{10, 10, 10, 255}}) // empty, visible clear
	g.Add(GroupOptions{From: 7, To: 8})                                     // empty, transparent: skipped
	g.Add(GroupOptions{From: -9, To: -1, Clear: color.RGBA{A: 255}})        // empty, below every item
	r.SetGroups(&g)
	r.Draw(newTarget(32, 32), q, &Camera{}, 1)
	// Quads batch per target: layer 0 and layer 5 on the screen, layers 1
	// and 2 in the first group. Plus one composite per group.
	if st := r.Stats(); st.Items != 4 || st.Groups != 3 || st.Quads != 4 || st.DrawCalls != 3+3 {
		t.Fatalf("Stats = %+v, want 4 items, 3 groups, 4 quads, 6 draw calls", st)
	}

	r.SetGroups(nil)
	r.Draw(newTarget(32, 32), q, &Camera{}, 1)
	if st := r.Stats(); st.Groups != 0 || st.DrawCalls != 1 {
		t.Fatalf("Stats without groups = %+v", st)
	}
}

// TestDrawEmptyGroups: a group without items runs its shader only with
// ShadeEmpty, and shows nothing at all while its layers are hidden or below
// the floor.
func TestDrawEmptyGroups(t *testing.T) {
	e := newAssetEnv(t, fstest.MapFS{"fx/g.kage": textFile(kageFlash)}, 0)
	sc := e.srv.NewScope("fx")
	sh := LoadShader(sc, "fx/g.kage")
	e.settle(sc)
	r := NewRenderer(StoresOf(e.srv))
	tests := map[string]struct {
		opts   GroupOptions
		hidden []int16
		floor  int16
		want   int
	}{
		"shader":                  {GroupOptions{Shader: sh}, nil, math.MinInt16, 0},
		"shade empty":             {GroupOptions{Shader: sh, ShadeEmpty: true}, nil, math.MinInt16, 1},
		"without a shader":        {GroupOptions{ShadeEmpty: true}, nil, math.MinInt16, 0},
		"off":                     {GroupOptions{Shader: sh, ShadeEmpty: true, Off: true}, nil, math.MinInt16, 0},
		"no composite":            {GroupOptions{Shader: sh, ShadeEmpty: true, NoComposite: true}, nil, math.MinInt16, 0},
		"one layer hidden":        {GroupOptions{Shader: sh, ShadeEmpty: true}, []int16{3}, math.MinInt16, 1},
		"hidden":                  {GroupOptions{Shader: sh, ShadeEmpty: true}, []int16{3, 4}, math.MinInt16, 0},
		"clear, hidden":           {GroupOptions{Clear: color.RGBA{A: 255}}, []int16{3, 4}, math.MinInt16, 0},
		"below the floor":         {GroupOptions{Shader: sh, ShadeEmpty: true}, nil, 5, 0},
		"partly below the floor":  {GroupOptions{Shader: sh, ShadeEmpty: true}, nil, 4, 1},
		"below the floor, hidden": {GroupOptions{Shader: sh, ShadeEmpty: true}, []int16{4}, 4, 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var g GroupConfig
			tc.opts.From, tc.opts.To = 3, 4
			g.Add(tc.opts)
			r.SetGroups(&g)
			var cfg LayerConfig
			for _, l := range tc.hidden {
				cfg.SetHidden(l, HideEditor, true)
			}
			var q Queue
			q.SetMinLayer(tc.floor)
			q.Sort(&cfg, r.stores.Sprites)
			r.Draw(newTarget(8, 8), &q, &Camera{}, 1)
			if got := r.Stats().Groups; got != tc.want {
				t.Errorf("%d groups composited, want %d", got, tc.want)
			}
		})
	}
}

// TestDrawGroupsNoComposite checks that NoComposite groups are drawn into but
// never composited, empty with a visible Clear included.
func TestDrawGroupsNoComposite(t *testing.T) {
	r, q := groupScene(t)
	var g GroupConfig
	g.Add(GroupOptions{From: 1, To: 2, NoComposite: true})
	g.Add(GroupOptions{From: 3, To: 4, NoComposite: true, Clear: color.RGBA{10, 10, 10, 255}})
	r.SetGroups(&g)
	r.Draw(newTarget(32, 32), q, &Camera{}, 1)
	// Layer 0, the group and layer 5 are three batches, with no composite.
	if st := r.Stats(); st.Groups != 0 || st.Quads != 4 || st.DrawCalls != 3 {
		t.Fatalf("Stats = %+v, want 0 groups, 4 quads, 3 draw calls", st)
	}
}

// TestDrawGroupsNoAllocs checks that groups add no allocations of their own
// after the first frame: compared with the same Draw without groups, the
// extra allocations are Ebiten's own cost of the extra fills and draws.
func TestDrawGroupsNoAllocs(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	files := fstest.MapFS{"fx/g.kage": textFile(kageFlash)}
	e := newAssetEnv(t, files, 0)
	sprite := e.loadSheet(files, "s", 1)[0]
	sc := e.srv.NewScope("fx")
	sh := LoadShader(sc, "fx/g.kage")
	e.settle(sc)
	r := NewRenderer(StoresOf(e.srv))
	var q Queue
	for i := range 300 {
		q.Sprite(int16(i%6), sprite, gfx.Vec2{X: float32(i % 50)}, gfx.Vec2{X: float32(i % 50)})
	}
	q.Sort(nil, r.stores.Sprites)
	dst := newTarget(64, 64)
	cam := &Camera{}

	r.Draw(dst, &q, cam, 1)
	plain := testing.AllocsPerRun(10, func() { r.Draw(dst, &q, cam, 1) })

	var g GroupConfig
	g.Add(GroupOptions{From: 1, To: 2})
	g.Add(GroupOptions{From: 3, To: 3, Shader: sh, SampleBelow: true, Clear: color.RGBA{20, 20, 20, 255}})
	g.Add(GroupOptions{From: 7, To: 7, Blend: BlendMultiply, Clear: color.RGBA{60, 60, 60, 255}})
	r.SetGroups(&g)
	r.Draw(dst, &q, cam, 1) // allocates the group images
	grouped := testing.AllocsPerRun(10, func() { r.Draw(dst, &q, cam, 1) })

	// Ebiten's own cost per call, outside a running game (a shader draw
	// costs one more than DrawImage, see TestDrawShadedNoAllocs).
	src := ebiten.NewImage(4, 4)
	var opts ebiten.DrawImageOptions
	dst.DrawImage(src, &opts)
	perCall := testing.AllocsPerRun(100, func() { dst.DrawImage(src, &opts) })
	fill := testing.AllocsPerRun(100, func() { src.Fill(color.Black) })

	// 3 composites + 1 below copy, 3 clears; slack as in TestDrawNoAllocs.
	const slack = 16
	if limit := plain + 4*(perCall+1) + 3*fill + slack; grouped > limit {
		t.Fatalf("allocs per Draw: %v with groups, %v without (limit %v)", grouped, plain, limit)
	}
	t.Logf("allocs per Draw: %v with groups, %v without; Ebiten per draw %v, per fill %v", grouped, plain, perCall, fill)
}

func TestGroupRemove(t *testing.T) {
	var c GroupConfig
	a := c.Add(GroupOptions{From: 0, To: 99})
	b := c.Add(GroupOptions{From: 100, To: 199, Blend: BlendAdditive})
	d := c.Add(GroupOptions{From: 300, To: 399})
	if c.Free(50, 150) || c.Free(199, 199) || !c.Free(200, 299) || c.Free(5, 4) {
		t.Fatal("Free before Remove")
	}

	c.Remove(b)
	if c.Len() != 2 || !slices.Equal(c.order, []GroupID{a, d}) {
		t.Fatalf("after Remove: Len %d, order %v", c.Len(), c.order)
	}
	if c.Options(d).From != 300 || c.Options(a).To != 99 {
		t.Fatal("Remove changed another group")
	}
	if !c.Free(100, 199) {
		t.Fatal("removed range is not free")
	}
	mustPanic(t, "render: unknown group", func() { c.Options(b) })
	mustPanic(t, "render: unknown group", func() { c.Set(b, GroupOptions{From: 100, To: 100}) })
	mustPanic(t, "render: unknown group", func() { c.Remove(b) })
	mustPanic(t, "render: unknown group", func() { c.Remove(GroupID(9)) })

	// Add reuses the tombstone; the range may overlap the removed group's.
	e := c.Add(GroupOptions{From: 150, To: 160})
	if e != b || c.Len() != 3 || !slices.Equal(c.order, []GroupID{a, e, d}) {
		t.Fatalf("re-Add = %d, order %v", e, c.order)
	}
	if c.Options(e).Blend != BlendNormal {
		t.Fatal("re-Add kept the removed group's options")
	}
}

// TestDrawGroupRemoved checks that the renderer stops drawing into a removed
// group, frees its image, and that a post pass naming it panics.
func TestDrawGroupRemoved(t *testing.T) {
	r, q := groupScene(t)
	var g GroupConfig
	keep := g.Add(GroupOptions{From: 1, To: 1})
	gone := g.Add(GroupOptions{From: 2, To: 2})
	r.SetGroups(&g)
	r.Draw(newTarget(32, 32), q, &Camera{}, 1)
	if st := r.Stats(); st.Groups != 2 || r.targets[gone] == nil {
		t.Fatalf("Stats = %+v, targets %v", st, r.targets)
	}

	g.Remove(gone)
	r.Draw(newTarget(32, 32), q, &Camera{}, 1)
	if st := r.Stats(); st.Groups != 1 {
		t.Fatalf("Stats after Remove = %+v, want 1 group", st)
	}
	if r.targets[gone] != nil || r.targets[keep] == nil {
		t.Fatalf("targets after Remove = %v", r.targets)
	}

	checkTarget(0, TargetGroup(keep), 0, &g)
	mustPanic(t, "render: unknown post target", func() { checkTarget(0, TargetGroup(gone), 0, &g) })
}

// TestDrawLayersPlain: plain layers draw as if every group were off, except a
// NoComposite one, whose items must not reach the screen.
func TestDrawLayersPlain(t *testing.T) {
	r, q, _ := postEnv(t)
	dst := newTarget(32, 32)
	var layers LayerConfig
	q.Sort(&layers, SpriteStore{})
	var g GroupConfig
	r.SetGroups(&g)
	r.Draw(dst, q, &Camera{}, 1)
	bare := r.Stats()
	opts := GroupOptions{From: 0, To: 9, Clear: color.RGBA{A: 255}}
	id := g.Add(opts)
	g.Add(GroupOptions{From: 20, To: 29, Clear: color.RGBA{A: 255}}) // empty
	layers.SetPlain(true)
	r.Draw(dst, q, &Camera{}, 1)
	if st := r.Stats(); st.Groups != 0 || st.DrawCalls != bare.DrawCalls {
		t.Errorf("plain: %+v, want the draw calls of %+v", st, bare)
	}
	if g.Options(id) != opts {
		t.Errorf("plain changed the group to %+v", g.Options(id))
	}
	mask := opts
	mask.NoComposite = true
	g.Set(id, mask)
	r.Draw(dst, q, &Camera{}, 1)
	if r.begun[id] != r.frame {
		t.Error("the items of a NoComposite group draw onto the screen")
	}
	g.Set(id, opts)
	layers.SetPlain(false)
	r.Draw(dst, q, &Camera{}, 1)
	if st := r.Stats(); st.Groups != 2 {
		t.Errorf("effects back: %+v, want 2 groups", st)
	}
}

// TestDrawGroupOff: a group that is off costs nothing, neither with items in
// its layers nor with a visible Clear, and works again when it is on.
func TestDrawGroupOff(t *testing.T) {
	r, q, _ := postEnv(t)
	dst := newTarget(32, 32)
	var g GroupConfig
	r.SetGroups(&g)
	r.Draw(dst, q, &Camera{}, 1)
	plain := r.Stats()
	opts := GroupOptions{From: 0, To: 9, Clear: color.RGBA{A: 255}}
	id := g.Add(opts)
	r.Draw(dst, q, &Camera{}, 1)
	if st := r.Stats(); st.Groups != 1 {
		t.Fatalf("on: %+v", st)
	}
	off := opts
	off.Off = true
	g.Set(id, off)
	r.Draw(dst, q, &Camera{}, 1)
	if st := r.Stats(); st.Groups != 0 || st.DrawCalls != plain.DrawCalls || r.begun[id] == r.frame {
		t.Errorf("off: %+v, want the draw calls of %+v", st, plain)
	}
	if n := testing.AllocsPerRun(20, func() { g.Set(id, off); g.Set(id, opts) }); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}
}
