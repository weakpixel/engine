package game

import (
	"fmt"

	"github.com/weakpixel/asset"

	"github.com/weakpixel/engine/render"
)

// UpdatePost takes a list that differs from [Engine.PostEffects] only in
// values: Params, Off and the numbers of a bloom. They show in the next frame.
// It never changes which passes there are, so a slider can call it in every
// tick, and it allocates nothing when it takes the list.
//
// A value that [Engine.SetPost] or [Engine.SetPostParam] changed stays until
// the list changes that value itself. While a list of [Engine.ReconfigurePost]
// waits, UpdatePost changes the waiting one.
//
// It returns [ErrPostStructure] for a list that differs in more, and the
// problems of [CheckPostEffects] for a bad one. Nothing changes then. list is
// not kept.
func (e *Engine) UpdatePost(list []PostEffect) error {
	set := e.postEffects.latest()
	if ComparePost(set.conf, list) != PostStructure {
		// The same names, kinds and order as a checked list: no need to check.
		set.update(list)
		e.showPostValues()
		return nil
	}
	if err := CheckPostEffects(list); err != nil {
		return err
	}
	return ErrPostStructure
}

// ReconfigurePost replaces the effects of [Config.Post] by list while the game
// runs: effects can come, go, change places, their shader or their kind, and
// be final or not. The world, the scenes and what the game added to
// [Engine.Post] are not touched.
//
// The new list takes effect as a whole at the start of an Update, before any
// system runs, once its new shaders are loaded. Until then the old effects
// stay and [Engine.PostPending] is true. A shader that fails to load does not
// hold the list up: Config.OnAssetError gets the error and the effect does
// nothing until the file is repaired. A list that differs only in values takes
// effect at once, as with [Engine.UpdatePost]. A second call replaces a list
// that still waits.
//
// An effect that keeps its name also keeps what [Engine.SetPost] and
// [Engine.SetPostParam] changed, unless the list changes that value; with
// another shader or kind its numbers start from the list. The methods that
// take a name know the old effects until the new ones take effect, and panic
// for a removed one afterwards ([Engine.HasPost]).
//
// It returns the problems of [CheckPostEffects], or an error for a new final
// effect while the game set a final pass of its own. Nothing changes then.
// list is not kept. It loads shaders and allocates: call it when a list
// changes, not in every tick. Like [asset.Load] it panics after Close.
func (e *Engine) ReconfigurePost(list []PostEffect) error {
	if err := CheckPostEffects(list); err != nil {
		return err
	}
	px := &e.postEffects
	if ComparePost(px.active.conf, list) != PostStructure {
		px.dropWaiting() // back to the effects that run
	}
	if set := px.latest(); ComparePost(set.conf, list) != PostStructure {
		set.update(list)
		e.showPostValues()
		return nil
	}
	if n := len(list); n > 0 && list[n-1].Final && e.post.Final != nil {
		return fmt.Errorf("%q: the game has a final pass of its own", list[n-1].Name)
	}
	next := e.newPostSet(list)
	px.dropWaiting() // after the load, so shaders in both stay loaded
	px.waiting = next
	return nil
}

// PostPending reports whether a list of [Engine.ReconfigurePost] waits for its
// shaders or for the next Update.
func (e *Engine) PostPending() bool { return e.postEffects.waiting != nil }

// PostEffects returns a copy of the list the engine was configured with last:
// [Config.Post], or what [Engine.UpdatePost] or [Engine.ReconfigurePost] took
// since, a waiting list included. What SetPost and SetPostParam changed is not
// in it.
func (e *Engine) PostEffects() []PostEffect { return clonePost(e.postEffects.latest().conf) }

// applyPost makes a waiting list the active one when its shaders are loaded or
// failed. Update calls it between two ticks.
func (e *Engine) applyPost() {
	px := &e.postEffects
	next := px.waiting
	if next == nil || !next.settled(e.stores.Shaders) {
		return
	}
	old := px.active
	next.keep(old)
	px.active, px.waiting = next, nil
	// One assignment, so no frame shows a part of the change.
	e.post.Before = next.chain
	e.showPostValues()
	old.scope.Release()
}

// showPostValues writes the values of the active effects into their chain.
func (e *Engine) showPostValues() {
	set := e.postEffects.active
	for i := range set.list {
		set.show(i, e.postEffects.hidden)
	}
}

// postEffects are the effects of the engine.
type postEffects struct {
	active *postSet
	// waiting replaces active at the start of an Update, nil for none.
	waiting *postSet
	// hidden switches all of them off, whatever each one says.
	hidden bool
}

// latest returns the set that was asked for last.
func (px *postEffects) latest() *postSet {
	if px.waiting != nil {
		return px.waiting
	}
	return px.active
}

func (px *postEffects) dropWaiting() {
	if px.waiting != nil {
		px.waiting.scope.Release()
		px.waiting = nil
	}
}

// postSet is a list of effects with the chain that runs them. The chain is
// built once: another structure is another set.
type postSet struct {
	conf  []PostEffect // the set's own copy
	list  []postEffect // one for each of conf
	chain *render.PostChain
	scope *asset.Scope // holds the shaders
}

// postEffect is how one [PostEffect] runs.
type postEffect struct {
	now   postValues
	first int          // the index of its first pass; not for a final one
	bloom render.Bloom // for a Bloom
}

// newPostSet builds the chain of a checked list and starts loading its
// shaders. The caller shows the values.
func (e *Engine) newPostSet(list []PostEffect) *postSet {
	set := &postSet{
		conf:  clonePost(list),
		list:  make([]postEffect, len(list)),
		chain: &render.PostChain{},
		scope: e.assets.NewScope("post effects"),
	}
	chain := set.chain
	for i := range set.conf {
		conf, fx := &set.conf[i], &set.list[i]
		*fx = postEffect{now: postValuesOf(conf), first: len(chain.Passes)}
		if conf.Bloom != nil {
			fx.bloom = chain.AddBloom(fx.now.bloom())
			continue
		}
		pass := render.Pass{Shader: render.LoadShader(set.scope, conf.Shader)}
		if conf.Final {
			chain.Final = &pass
		} else {
			chain.Passes = append(chain.Passes, pass)
		}
	}
	return set
}

// index returns the index of the effect name, -1 for none.
func (s *postSet) index(name string) int {
	for i := range s.conf {
		if s.conf[i].Name == name {
			return i
		}
	}
	return -1
}

// pass returns the pass of effect i, which has a shader.
func (s *postSet) pass(i int) *render.Pass {
	if s.conf[i].Final {
		return s.chain.Final
	}
	return &s.chain.Passes[s.list[i].first]
}

// show writes the values of effect i into the chain.
func (s *postSet) show(i int, hidden bool) {
	fx := &s.list[i]
	off := fx.now.off || hidden
	if s.conf[i].Bloom != nil {
		fx.bloom.Set(s.chain, fx.now.bloom())
		fx.bloom.SetOff(s.chain, off)
		return
	}
	p := s.pass(i)
	p.Params, p.Off = fx.now.params, off
}

// update takes the values of list, which has the structure of the set.
func (s *postSet) update(list []PostEffect) {
	for i := range s.conf {
		conf := &s.conf[i]
		old, next := postValuesOf(conf), postValuesOf(&list[i])
		conf.Off, conf.Params = list[i].Off, list[i].Params
		if conf.Bloom != nil {
			*conf.Bloom = *list[i].Bloom
		}
		s.list[i].now.follow(old, next)
	}
}

// keep takes over what the game changed on the effects of old that s still
// has.
func (s *postSet) keep(old *postSet) {
	for i := range s.conf {
		conf := &s.conf[i]
		k := old.index(conf.Name)
		if k < 0 {
			continue
		}
		now, next := old.list[k].now, postValuesOf(conf)
		now.follow(postValuesOf(&old.conf[k]), next)
		if old.conf[k].Shader != conf.Shader {
			// Another shader, or a bloom on one side: the numbers mean
			// something else now.
			now.params = next.params
		}
		s.list[i].now = now
	}
}

// settled reports whether every shader is loaded or failed.
func (s *postSet) settled(shaders render.ShaderStore) bool {
	for i := range s.conf {
		if s.conf[i].Bloom != nil {
			continue
		}
		if _, st := shaders.Lookup(s.pass(i).Shader); st != asset.Ready && st != asset.Failed {
			return false
		}
	}
	return true
}
