package game

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

const kagePlain = `//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return imageSrc0At(src) + Params
}
`

// livePost is an engine with loadable shaders a.kage, b.kage and c.kage, and
// bad.kage, which does not compile. Its workers are off, so a shader is loaded
// by the first Update after the call.
func livePost(t *testing.T, post []PostEffect, change func(*Config)) (e *Engine, errs *[]error) {
	t.Helper()
	files := fstest.MapFS{"bad.kage": {Data: []byte("package main")}}
	for _, name := range []string{"a.kage", "b.kage", "c.kage"} {
		files[name] = &fstest.MapFile{Data: []byte(kagePlain)}
	}
	errs = &[]error{}
	cfg := Config{NoAudio: true, InlineAssets: true, Post: post, FS: files, OnAssetError: func(err error) { *errs = append(*errs, err) }}
	if change != nil {
		change(&cfg)
	}
	e = New(cfg)
	t.Cleanup(e.Close)
	return e, errs
}

func tick(t *testing.T, e *Engine, n int) {
	t.Helper()
	for range n {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
}

// settlePost runs Updates until no list waits.
func settlePost(t *testing.T, e *Engine) {
	t.Helper()
	for range 10 {
		if !e.PostPending() {
			return
		}
		tick(t, e, 1)
	}
	t.Fatal("the list still waits after 10 ticks")
}

// postRuns describes the chain of the effects: "bloom", or the key of a
// shader, "final:" before the final one.
func postRuns(e *Engine) []string {
	var got []string
	c := e.Post().Before
	for i := 0; i < len(c.Passes); i++ {
		if k := e.stores.Shaders.Key(c.Passes[i].Shader).Path; k != "" {
			got = append(got, k)
			continue
		}
		got = append(got, "bloom")
		i += 4
	}
	if c.Final != nil {
		got = append(got, "final:"+e.stores.Shaders.Key(c.Final.Shader).Path)
	}
	return got
}

func TestReconfigurePost(t *testing.T) {
	a, b, c := PostEffect{Name: "a", Shader: "a.kage"}, PostEffect{Name: "b", Shader: "b.kage"}, PostEffect{Name: "c", Shader: "c.kage"}
	bloom := PostEffect{Name: "bloom", Bloom: &render.BloomOptions{Strength: 2}}
	as := func(fx PostEffect, change func(*PostEffect)) PostEffect { change(&fx); return fx }
	final := func(fx PostEffect) PostEffect { return as(fx, func(p *PostEffect) { p.Final = true }) }
	for name, tt := range map[string]struct {
		from, to []PostEffect
		want     []string
	}{
		"first effect":     {nil, []PostEffect{a}, []string{"a.kage"}},
		"add":              {[]PostEffect{a}, []PostEffect{a, bloom, b}, []string{"a.kage", "bloom", "b.kage"}},
		"add before":       {[]PostEffect{a}, []PostEffect{bloom, a}, []string{"bloom", "a.kage"}},
		"remove":           {[]PostEffect{bloom, a, b}, []PostEffect{b}, []string{"b.kage"}},
		"remove all":       {[]PostEffect{bloom, final(a)}, nil, nil},
		"reorder":          {[]PostEffect{a, bloom, b}, []PostEffect{b, a, bloom}, []string{"b.kage", "a.kage", "bloom"}},
		"another shader":   {[]PostEffect{a}, []PostEffect{as(a, func(p *PostEffect) { p.Shader = "c.kage" })}, []string{"c.kage"}},
		"shader to bloom":  {[]PostEffect{a}, []PostEffect{as(bloom, func(p *PostEffect) { p.Name = "a" })}, []string{"bloom"}},
		"bloom to shader":  {[]PostEffect{bloom}, []PostEffect{as(a, func(p *PostEffect) { p.Name = "bloom" })}, []string{"a.kage"}},
		"final added":      {[]PostEffect{a}, []PostEffect{a, final(c)}, []string{"a.kage", "final:c.kage"}},
		"final removed":    {[]PostEffect{a, final(c)}, []PostEffect{a}, []string{"a.kage"}},
		"final moved":      {[]PostEffect{a, final(c)}, []PostEffect{c, final(a)}, []string{"c.kage", "final:a.kage"}},
		"no longer final":  {[]PostEffect{a, final(c)}, []PostEffect{a, c}, []string{"a.kage", "c.kage"}},
		"same shaders too": {[]PostEffect{a}, []PostEffect{a, as(a, func(p *PostEffect) { p.Name = "again" })}, []string{"a.kage", "a.kage"}},
	} {
		t.Run(name, func(t *testing.T) {
			e, errs := livePost(t, tt.from, nil)
			tick(t, e, 2)
			old := postRuns(e)
			if err := e.ReconfigurePost(tt.to); err != nil {
				t.Fatal(err)
			}
			if !e.PostPending() || !slices.Equal(postRuns(e), old) {
				t.Errorf("pending %v, runs %v: want the old effects until an Update", e.PostPending(), postRuns(e))
			}
			settlePost(t, e)
			if got := postRuns(e); !slices.Equal(got, tt.want) {
				t.Errorf("runs %v, want %v", got, tt.want)
			}
			if ComparePost(e.PostEffects(), tt.to) != PostSame || len(*errs) > 0 {
				t.Errorf("effects %+v, errors %v", e.PostEffects(), *errs)
			}
			for _, fx := range tt.to {
				if !e.HasPost(fx.Name) || !e.PostOn(fx.Name) {
					t.Errorf("effect %q is not there and on", fx.Name)
				}
			}
		})
	}
}

// TestReconfigurePostWaits: the old effects stay while a new shader loads, and
// the new list comes in at the start of a tick, before any system.
func TestReconfigurePostWaits(t *testing.T) {
	e, _ := livePost(t, []PostEffect{{Name: "a", Shader: "a.kage"}}, nil)
	var seen []bool // in input, then in post
	look := func(ctx *Context) { seen = append(seen, ctx.Engine.HasPost("b")) }
	e.AddSystem(StageInput, "first", look)
	e.AddSystem(StagePost, "last", look)
	tick(t, e, 2)
	if err := e.ReconfigurePost([]PostEffect{{Name: "b", Shader: "b.kage"}}); err != nil {
		t.Fatal(err)
	}
	seen = nil
	tick(t, e, 1) // loads the shader
	if !e.PostPending() || !e.HasPost("a") || e.HasPost("b") {
		t.Fatal("the new list did not wait for its shader")
	}
	tick(t, e, 1)
	if e.PostPending() || e.HasPost("a") || !slices.Equal(seen, []bool{false, false, true, true}) {
		t.Errorf("pending %v, b seen by the systems: %v", e.PostPending(), seen)
	}
	mustPanic(t, `game: SetPost: unknown post effect "a"`, func() { e.SetPost("a", true) })
}

// TestReconfigurePostFailedShader: a broken shader does not hold the list up.
func TestReconfigurePostFailedShader(t *testing.T) {
	e, errs := livePost(t, nil, nil)
	if err := e.ReconfigurePost([]PostEffect{{Name: "bad", Shader: "bad.kage"}, {Name: "none", Shader: "none.kage"}, {Name: "a", Shader: "a.kage"}}); err != nil {
		t.Fatal(err)
	}
	settlePost(t, e)
	if len(*errs) != 2 || !e.HasPost("bad") || !e.stores.Shaders.Ready(e.Post().Before.Passes[2].Shader) {
		t.Errorf("errors %v, has bad: %v", *errs, e.HasPost("bad"))
	}
}

// TestReconfigurePostKeeps: what the game changed stays, by name and value.
func TestReconfigurePostKeeps(t *testing.T) {
	from := []PostEffect{
		{Name: "a", Shader: "a.kage", Params: [4]float32{1, 1}},
		{Name: "b", Shader: "b.kage", Params: [4]float32{1, 1}},
		{Name: "bloom", Bloom: &render.BloomOptions{Strength: 2}},
	}
	e, _ := livePost(t, from, nil)
	tick(t, e, 2)
	for _, name := range []string{"a", "b", "bloom"} {
		e.SetPost(name, false)
		e.SetPostParam(name, 1, 5)
	}
	e.ShowPost(false)
	if err := e.ReconfigurePost([]PostEffect{
		{Name: "bloom", Bloom: &render.BloomOptions{Strength: 2, Radius: 3}},
		{Name: "a", Shader: "a.kage", Params: [4]float32{2, 1}},
		{Name: "b", Shader: "c.kage", Params: [4]float32{1, 1}},
		{Name: "new", Shader: "b.kage", Params: [4]float32{1, 1}},
	}); err != nil {
		t.Fatal(err)
	}
	// Changes of the game while the list waits count too.
	e.SetPostParam("a", 2, 8)
	settlePost(t, e)
	params := func(name string) (p [4]float32) {
		for i := range p {
			p[i] = e.PostParam(name, i)
		}
		return p
	}
	for name, want := range map[string][4]float32{"bloom": {0.7, 5, 3}, "a": {2, 5, 8}, "b": {1, 1}, "new": {1, 1}} {
		if got := params(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
		if on := e.PostOn(name); on != (name == "new") {
			t.Errorf("%s is on: %v", name, on)
		}
	}
	for i, p := range e.Post().Before.Passes {
		if !p.Off {
			t.Errorf("pass %d runs while the effects are hidden", i)
		}
	}
	e.ShowPost(true)
	if ps := e.Post().Before.Passes; ps[7].Off || !ps[6].Off || ps[5].Params != [4]float32{2, 5, 8} {
		t.Errorf("shown again: %+v", ps[5:])
	}
	e.ResetPost()
	if !e.PostOn("a") || params("a") != [4]float32{2, 1} || params("bloom") != [4]float32{0.7, 2, 3} {
		t.Errorf("after ResetPost: a %v, bloom %v, want the new list", params("a"), params("bloom"))
	}
}

// TestReconfigurePostAgain: the last call wins, and only it holds shaders.
func TestReconfigurePostAgain(t *testing.T) {
	one := func(name string) []PostEffect { return []PostEffect{{Name: name, Shader: name + ".kage"}} }
	call := func(e *Engine, list []PostEffect) {
		t.Helper()
		if err := e.ReconfigurePost(list); err != nil {
			t.Fatal(err)
		}
	}
	state := func(e *Engine, name string) asset.State {
		_, st := e.stores.Shaders.Lookup(render.LoadShader(e.Assets().NewScope("test"), name+".kage"))
		return st
	}
	e, _ := livePost(t, one("a"), nil)
	tick(t, e, 2)
	call(e, one("b"))
	call(e, one("c"))
	settlePost(t, e)
	tick(t, e, 1)
	if got := postRuns(e); !slices.Equal(got, []string{"c.kage"}) {
		t.Fatalf("runs %v, want the last list", got)
	}
	if a, b, c := state(e, "a"), state(e, "b"), state(e, "c"); a == asset.Ready || b == asset.Ready || c != asset.Ready {
		t.Errorf("a %v, b %v, c %v: want only the shader in use loaded", a, b, c)
	}

	// Back to the effects that run: nothing waits any more.
	call(e, one("b"))
	list := one("c")
	list[0].Params[0] = 3
	call(e, list)
	if e.PostPending() || e.PostParam("c", 0) != 3 {
		t.Errorf("pending %v, param %v", e.PostPending(), e.PostParam("c", 0))
	}

	// Values of a waiting list.
	call(e, one("b"))
	next := one("b")
	next[0].Params[0] = 4
	if err := e.UpdatePost(next); err != nil || !e.PostPending() {
		t.Fatalf("%v, pending %v", err, e.PostPending())
	}
	next[0].Params[1] = 5
	call(e, next)
	settlePost(t, e)
	if e.PostParam("b", 0) != 4 || e.PostParam("b", 1) != 5 {
		t.Errorf("params %v %v", e.PostParam("b", 0), e.PostParam("b", 1))
	}
}

func TestReconfigurePostRefuses(t *testing.T) {
	from := []PostEffect{{Name: "a", Shader: "a.kage"}}
	e, _ := livePost(t, from, nil)
	e.Post().Final = &render.Pass{}
	for want, list := range map[string][]PostEffect{
		"effect 0 has no name":                      {{Shader: "a.kage"}},
		`"x": "/x.kage" is not an asset key`:        {{Name: "x", Shader: "/x.kage"}},
		`"b": the game has a final pass of its own`: {{Name: "b", Shader: "b.kage", Final: true}},
	} {
		if err := e.ReconfigurePost(list); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v, want %s", err, want)
		}
	}
	if e.PostPending() || ComparePost(e.PostEffects(), from) != PostSame {
		t.Error("a refused list changed the effects")
	}
}

// TestReconfigurePostLeavesTheGame: the passes, targets and blooms of the game,
// its entities and its clock do not notice.
func TestReconfigurePostLeavesTheGame(t *testing.T) {
	e, _ := livePost(t, []PostEffect{{Name: "bloom", Bloom: &render.BloomOptions{}}, {Name: "a", Shader: "a.kage"}}, nil)
	own := e.Post()
	target := own.AddTarget(render.Target{Scale: 3})
	bloom := own.AddBloom(render.BloomOptions{})
	ent := ecs.NewEntity1(e.World(), gfx.Transform{Pos: gfx.Vec2{X: 4}})
	tick(t, e, 3)
	passes, targets := slices.Clone(own.Passes), slices.Clone(own.Targets)
	at, elapsed := e.Tick(), e.clock.Elapsed
	if err := e.ReconfigurePost([]PostEffect{{Name: "b", Shader: "b.kage"}}); err != nil {
		t.Fatal(err)
	}
	settlePost(t, e)
	if e.Post() != own || ecs.GetResource[render.PostChain](e.World()) != own {
		t.Error("Post is another chain")
	}
	if !slices.Equal(own.Passes, passes) || !slices.Equal(own.Targets, targets) || target != 1 {
		t.Errorf("the game's chain changed: %+v", own)
	}
	bloom.Set(own, render.BloomOptions{Strength: 4})
	if own.Passes[4].Params[0] != 4 {
		t.Error("the game's bloom lost its passes")
	}
	if tr := ecs.GetComp[gfx.Transform](e.World(), ent); tr == nil || tr.Pos.X != 4 || e.Tick() <= at || e.clock.Elapsed <= elapsed {
		t.Errorf("transform %+v, tick %d after %d", tr, e.Tick(), at)
	}
}

// TestReconfigurePostPaused: a list takes effect while a tool pauses the game,
// and a tool that draws on change sees every change.
func TestReconfigurePostPaused(t *testing.T) {
	g := &gateTool{draw: true}
	e, _ := livePost(t, []PostEffect{{Name: "a", Shader: "a.kage"}}, func(c *Config) { c.Tool = g })
	screen := ebiten.NewImage(8, 8)
	for _, still := range []bool{true, false} {
		e.ToolTime().Paused = still
		for _, list := range [][]PostEffect{
			{{Name: "b", Shader: "b.kage"}},
			{{Name: "b", Shader: "b.kage", Final: true}},
			{{Name: "b", Shader: "b.kage", Final: true, Params: [4]float32{1}}},
			nil, // the last effect goes
			{{Name: "a", Shader: "a.kage"}},
		} {
			tick(t, e, 3)
			e.Draw(screen)
			if still && e.FrameChanged() {
				t.Fatal("changed right after a draw")
			}
			if err := e.ReconfigurePost(list); err != nil {
				t.Fatal(err)
			}
			settlePost(t, e)
			e.drawn.dirty = false // a loaded shader marks the frame too
			if !e.FrameChanged() {
				t.Errorf("clock stands still %v: a change to %+v is not reported", still, list)
			}
		}
	}
}

// TestClosePendingPost: closing the engine while a list waits is fine.
func TestClosePendingPost(t *testing.T) {
	e, _ := livePost(t, nil, nil)
	if err := e.ReconfigurePost([]PostEffect{{Name: "a", Shader: "a.kage"}}); err != nil {
		t.Fatal(err)
	}
	e.Close()
}

// TestStartupWaitsForPost: the initial load, which the startup screen shows,
// includes the shaders of the first list.
func TestStartupWaitsForPost(t *testing.T) {
	e, _ := livePost(t, []PostEffect{{Name: "a", Shader: "a.kage"}}, nil)
	if _, total := e.startupProgress(); e.initialLoadDone() || total != 1 {
		t.Errorf("done %v, %d assets, want to wait for the shader", e.initialLoadDone(), total)
	}
	tick(t, e, 1)
	if !e.initialLoadDone() {
		t.Error("still waiting with the shader loaded")
	}
}
