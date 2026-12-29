package game

import (
	"errors"
	"testing"

	"github.com/weakpixel/engine/render"
)

func TestComparePost(t *testing.T) {
	list := func(change func(l []PostEffect) []PostEffect) []PostEffect { return change(clonePost(testPost)) }
	set := func(change func(l []PostEffect)) []PostEffect {
		return list(func(l []PostEffect) []PostEffect { change(l); return l })
	}
	for name, tt := range map[string]struct {
		list []PostEffect
		want PostChange
	}{
		"same":            {clonePost(testPost), PostSame},
		"bloom default":   {set(func(l []PostEffect) { l[0].Bloom.Threshold = 0.7 }), PostSame},
		"bloom src":       {set(func(l []PostEffect) { l[0].Bloom.Src = render.TargetFrame }), PostSame},
		"off":             {set(func(l []PostEffect) { l[1].Off = false }), PostValues},
		"param":           {set(func(l []PostEffect) { l[1].Params[3] = 1 }), PostValues},
		"final param":     {set(func(l []PostEffect) { l[2].Params[0] = 1 }), PostValues},
		"bloom threshold": {set(func(l []PostEffect) { l[0].Bloom.Threshold = 0.1 }), PostValues},
		"bloom strength":  {set(func(l []PostEffect) { l[0].Bloom.Strength = 0.1 }), PostValues},
		"bloom radius":    {set(func(l []PostEffect) { l[0].Bloom.Radius = 3 }), PostValues},
		"name":            {set(func(l []PostEffect) { l[1].Name = "x" }), PostStructure},
		"shader":          {set(func(l []PostEffect) { l[1].Shader = "x.kage" }), PostStructure},
		"final":           {set(func(l []PostEffect) { l[2].Final = false }), PostStructure},
		"kind":            {set(func(l []PostEffect) { l[0].Bloom, l[0].Shader = nil, "x.kage" }), PostStructure},
		"order":           {set(func(l []PostEffect) { l[0], l[1] = l[1], l[0] }), PostStructure},
		"removed":         {list(func(l []PostEffect) []PostEffect { return l[:2] }), PostStructure},
		"value and order": {set(func(l []PostEffect) { l[0].Off = true; l[1], l[2] = l[2], l[1] }), PostStructure},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ComparePost(testPost, tt.list); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
			if got := ComparePost(tt.list, testPost); got != tt.want {
				t.Errorf("the other way round: got %d, want %d", got, tt.want)
			}
		})
	}
}

// TestUpdatePost: values show at once, what the game changed stays until the
// list changes it, and a refused list changes nothing.
func TestUpdatePost(t *testing.T) {
	e := newPostEngine(t, testPost)
	chain := e.Post().Before
	const grade = 5 // behind the passes of the bloom
	e.SetPost("crt", false)
	e.SetPostParam("grade", 1, 7)
	e.SetPostParam("bloom", 2, 4)

	list := e.PostEffects()
	list[0].Bloom.Strength = 3
	list[1].Off = false
	list[1].Params[0] = 0.25
	list[2].Params[2] = 6
	if err := e.UpdatePost(list); err != nil {
		t.Fatal(err)
	}
	if p := chain.Passes[4].Params[0]; p != 3 {
		t.Errorf("the strength of the bloom is %v", p)
	}
	if p := chain.Passes[grade]; p.Off || p.Params != [4]float32{0.25, 7} {
		t.Errorf("grade is %+v, want it on, with the param the game set", p)
	}
	if p := chain.Final; !p.Off || p.Params != [4]float32{0, 0, 6} {
		t.Errorf("crt is %+v, want it off as the game switched it", p)
	}
	if v := e.PostParam("bloom", 2); v != 4 {
		t.Errorf("the radius of the bloom is %v, want what the game set", v)
	}

	// The list changes the value itself: it wins.
	list[1].Params[1] = 1
	if err := e.UpdatePost(list); err != nil || e.PostParam("grade", 1) != 1 {
		t.Errorf("%v, param %v, want the list's 1", err, e.PostParam("grade", 1))
	}

	// The engine keeps copies: neither the caller's list nor the returned one
	// is the baseline.
	list[0].Bloom.Strength = 9
	e.PostEffects()[0].Bloom.Strength = 9
	if v := e.PostEffects()[0].Bloom.Strength; v != 3 {
		t.Errorf("a caller's list changed the engine's: strength %v", v)
	}
	list[0].Bloom.Strength = 3

	e.ShowPost(false)
	list[1].Params[0] = 0.75
	if err := e.UpdatePost(list); err != nil || !chain.Passes[grade].Off || !chain.Passes[0].Off {
		t.Errorf("%v: an update shows hidden effects", err)
	}
	e.ShowPost(true)
	e.ResetPost()
	if !e.PostOn("crt") || !e.PostOn("grade") || e.PostParam("grade", 0) != 0.75 || e.PostParam("bloom", 1) != 3 || e.PostParam("bloom", 2) != 1 {
		t.Error("ResetPost does not go back to the last list")
	}

	if n := testing.AllocsPerRun(50, func() {
		list[0].Bloom.Radius++
		list[2].Params[0]++
		if err := e.UpdatePost(list); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}

	before := e.PostEffects()
	bad := clonePost(before)
	bad[1].Name, bad[1].Params[0] = "", 5
	if err := e.UpdatePost(bad); err == nil || err.Error() != "effect 1 has no name" {
		t.Errorf("a bad list: %v", err)
	}
	if err := e.UpdatePost(before[:2]); !errors.Is(err, ErrPostStructure) {
		t.Errorf("a shorter list: %v", err)
	}
	if ComparePost(before, e.PostEffects()) != PostSame || e.PostPending() {
		t.Error("a refused list changed the effects")
	}
}

// TestConfigPostIsCopied: a caller that changes its list after New changes
// nothing.
func TestConfigPostIsCopied(t *testing.T) {
	list := clonePost(testPost)
	e := newPostEngine(t, list)
	list[0].Bloom.Strength = 9
	list[1].Name = "other"
	if ComparePost(e.PostEffects(), testPost) != PostSame {
		t.Errorf("the effects are %+v", e.PostEffects())
	}
	if err := e.UpdatePost(testPost); err != nil {
		t.Error(err)
	}
}
