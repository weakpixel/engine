package game

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/render"
)

var testPost = []PostEffect{
	{Name: "bloom", Bloom: &render.BloomOptions{Strength: 2}},
	{Name: "grade", Shader: "grade.kage", Params: [4]float32{0.5}, Off: true},
	{Name: "crt", Shader: "crt.kage", Final: true},
}

func newPostEngine(t *testing.T, post []PostEffect) *Engine {
	t.Helper()
	e := New(Config{NoAudio: true, InlineAssets: true, Post: post, OnAssetError: func(error) {}, FS: fstest.MapFS{}})
	t.Cleanup(e.Close)
	return e
}

// TestPostEffects: the effects are a chain before the game's own passes, are
// switched and changed by name while the game adds passes behind them, and
// go back to the config.
func TestPostEffects(t *testing.T) {
	e := newPostEngine(t, testPost)
	own, chain := e.Post(), e.Post().Before
	const grade = 5 // behind the passes of the bloom
	if len(chain.Passes) != grade+1 || chain.Final == nil {
		t.Fatalf("%d passes, final %v", len(chain.Passes), chain.Final)
	}
	if len(own.Passes) != 0 || len(own.Targets) != 0 || own.Final != nil {
		t.Fatalf("the game's own chain starts with %+v", own)
	}
	own.Passes = append(own.Passes, render.Pass{Params: [4]float32{9}})
	want := func(when string, bloom, gradeOn, crt bool) {
		t.Helper()
		if got := [3]bool{!chain.Passes[0].Off && !chain.Passes[4].Off, !chain.Passes[grade].Off, !chain.Final.Off}; got != [3]bool{bloom, gradeOn, crt} {
			t.Errorf("%s: bloom, grade, crt are on: %v", when, got)
		}
		if p := own.Passes[0]; p.Off || p.Params[0] != 9 {
			t.Errorf("%s: the game's own pass changed: %+v", when, p)
		}
	}
	want("at the start", true, false, true)
	if e.PostOn("grade") || !e.PostOn("crt") || !e.HasPost("bloom") || e.HasPost("nope") {
		t.Error("PostOn or HasPost is wrong at the start")
	}

	e.SetPost("grade", true)
	e.SetPost("crt", false)
	want("switched", true, true, false)
	e.ShowPost(false)
	want("hidden", false, false, false)
	e.SetPost("bloom", false)
	want("switched while hidden", false, false, false)
	e.ShowPost(true)
	want("shown again", false, true, false)

	e.SetPostParam("grade", 2, 3)
	e.SetPostParam("crt", 0, 4)
	e.SetPostParam("bloom", 1, 0.25)
	if chain.Passes[grade].Params != [4]float32{0.5, 0, 3} || chain.Final.Params[0] != 4 || chain.Passes[4].Params[0] != 0.25 {
		t.Errorf("params: grade %v, crt %v, bloom %v", chain.Passes[grade].Params, chain.Final.Params, chain.Passes[4].Params)
	}
	if e.PostParam("grade", 2) != 3 || e.PostParam("bloom", 1) != 0.25 || e.PostParam("bloom", 0) != 0.7 || e.PostParam("bloom", 3) != 0 {
		t.Error("PostParam is not what was set")
	}

	e.ResetPost()
	want("reset", true, false, true)
	if chain.Passes[grade].Params != [4]float32{0.5} || chain.Passes[4].Params[0] != 2 {
		t.Errorf("after the reset: grade %v, bloom %v", chain.Passes[grade].Params, chain.Passes[4].Params)
	}

	if n := testing.AllocsPerRun(50, func() { e.SetPost("grade", true); e.SetPostParam("bloom", 0, 0.5); e.ShowPost(true) }); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}
	mustPanic(t, `game: SetPost: unknown post effect "nope"`, func() { e.SetPost("nope", true) })
	mustPanic(t, `game: PostParam: unknown post effect "nope"`, func() { e.PostParam("nope", 0) })
	mustPanic(t, "game: SetPostParam: param 4 is not in 0..3", func() { e.SetPostParam("grade", 4, 0) })
}

func TestCheckPostEffects(t *testing.T) {
	if err := CheckPostEffects(testPost); err != nil {
		t.Error(err)
	}
	bloom := &render.BloomOptions{}
	for want, list := range map[string][]PostEffect{
		`"a": "../a.kage" is not an asset key`:   {{Name: "a", Shader: "../a.kage"}},
		`"a": "a\\b.kage" is not an asset key`:   {{Name: "a", Shader: `a\b.kage`}},
		`"a": "a.kage#x" is not an asset key`:    {{Name: "a", Shader: "a.kage#x"}},
		"effect 0 has no name":                   {{Shader: "a.kage"}},
		`"a": listed twice`:                      {{Name: "a", Shader: "a.kage"}, {Name: "a", Bloom: bloom}},
		`"a": neither a shader nor a bloom`:      {{Name: "a"}},
		`"a": a shader and a bloom`:              {{Name: "a", Shader: "a.kage", Bloom: bloom}},
		`"a": a bloom cannot be final`:           {{Name: "a", Bloom: bloom, Final: true}},
		`"a": only the last effect can be final`: {{Name: "a", Shader: "a.kage", Final: true}, {Name: "b", Bloom: bloom}},
	} {
		if err := CheckPostEffects(list); err == nil || err.Error() != want {
			t.Errorf("error %v, want %s", err, want)
		}
		mustPanic(t, "game: Config.Post: "+want, func() { New(Config{NoAudio: true, Post: list}) })
	}
}
