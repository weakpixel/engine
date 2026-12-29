package game

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/weakpixel/engine/render"
)

// PostEffect is an effect over the finished picture, screen layers included
// ([Config.Post]). It has a Shader or a Bloom.
type PostEffect struct {
	// Name is what [Engine.SetPost] and scripts call it by.
	Name string
	// Shader is the asset key of a Kage shader, which runs as the Shader of
	// a [render.Pass]. Until it is loaded the effect does nothing. It stays
	// loaded while an effect has it.
	Shader string
	// Params are the shader's "Params" uniform.
	Params [4]float32
	// Bloom lets the bright parts of the picture glow, nil for a Shader. Its
	// Src does not apply: it is the picture so far.
	Bloom *render.BloomOptions
	// Off starts the effect switched off.
	Off bool
	// Final runs the shader at the resolution of the window
	// ([render.PostChain].Final), for scanlines and other effects that need
	// real pixels. Only one effect can be final, and it is the last one.
	Final bool
}

// CheckPostEffects reports everything that is wrong with list, each problem
// starting with the effect's name; nil for a list that [Config.Post] takes.
func CheckPostEffects(list []PostEffect) error {
	var errs []error
	seen := map[string]bool{}
	for i, p := range list {
		add := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("%q: "+format, append([]any{p.Name}, args...)...))
		}
		switch {
		case p.Name == "":
			errs = append(errs, fmt.Errorf("effect %d has no name", i))
		case seen[p.Name]:
			add("listed twice")
		}
		seen[p.Name] = true
		switch {
		case p.Shader == "" && p.Bloom == nil:
			add("neither a shader nor a bloom")
		case p.Shader != "" && p.Bloom != nil:
			add("a shader and a bloom")
		case p.Shader != "" && !shaderKey(p.Shader):
			add("%q is not an asset key", p.Shader)
		case p.Final && p.Bloom != nil:
			add("a bloom cannot be final")
		case p.Final && i != len(list)-1:
			add("only the last effect can be final")
		}
	}
	return errors.Join(errs...)
}

// shaderKey reports whether key can be loaded as a file: asset.Load panics
// on a malformed key, and a list can come from a file.
func shaderKey(key string) bool {
	clean := path.Clean(key)
	return clean != "." && fs.ValidPath(clean) && !strings.ContainsAny(key, `\#`)
}

// installPost installs the effects of Config.Post.
func (e *Engine) installPost() {
	if err := CheckPostEffects(e.cfg.Post); err != nil {
		panic(fmt.Sprintf("game: Config.Post: %v", err))
	}
	set := e.newPostSet(e.cfg.Post)
	e.postEffects.active = set
	e.post.Before = set.chain
	e.showPostValues()
}

// postIndex returns the index of the effect name in the active set, or panics
// as method.
func (e *Engine) postIndex(method, name string) int {
	i := e.postEffects.active.index(name)
	if i < 0 {
		panic(fmt.Sprintf("game: %s: unknown post effect %q", method, name))
	}
	return i
}

// HasPost reports whether the engine has a post effect name: one of
// [Config.Post], or of the list that took effect since
// ([Engine.ReconfigurePost]).
func (e *Engine) HasPost(name string) bool { return e.postEffects.active.index(name) >= 0 }

// SetPost switches the effect name of [Config.Post] on or off, for a menu
// that lets the player turn the scanlines off. It lasts until it is called
// again, or a new list switches the effect ([Engine.UpdatePost]). It allocates
// nothing.
//
// It panics with `game: SetPost: unknown post effect "<name>"`.
func (e *Engine) SetPost(name string, on bool) {
	i := e.postIndex("SetPost", name)
	set := e.postEffects.active
	set.list[i].now.off = !on
	set.show(i, e.postEffects.hidden)
}

// PostOn reports whether the effect name is switched on. It panics as
// [Engine.SetPost] does.
func (e *Engine) PostOn(name string) bool {
	return !e.postEffects.active.list[e.postIndex("PostOn", name)].now.off
}

// SetPostParam sets number i of the effect name of [Config.Post]: of the
// Params of its shader (0 is Params.x, 3 is Params.w), or of a bloom the
// threshold (0), the strength (1) or the radius (2); 3 does nothing there. It
// lasts until it is set again, or a new list changes the number
// ([Engine.UpdatePost]). It allocates nothing.
//
// It panics with `game: SetPostParam: ` and `unknown post effect "<name>"` or
// `param <i> is not in 0..3`.
func (e *Engine) SetPostParam(name string, i int, v float32) {
	const method = "SetPostParam"
	k := e.postIndex(method, name)
	checkParam(method, i)
	set := e.postEffects.active
	if set.conf[k].Bloom != nil && i == 3 {
		return
	}
	set.list[k].now.params[i] = v
	set.show(k, e.postEffects.hidden)
}

// PostParam returns the number [Engine.SetPostParam] sets, to ease from it; 0
// for number 3 of a bloom. It panics as SetPostParam does.
func (e *Engine) PostParam(name string, i int) float32 {
	const method = "PostParam"
	k := e.postIndex(method, name)
	checkParam(method, i)
	return e.postEffects.active.list[k].now.params[i]
}

// ShowPost shows or hides all post effects of the engine at once and keeps
// what each one is switched to. The level editor hides them while a document
// is edited. Passes that code adds to [Engine.Post] are not touched.
func (e *Engine) ShowPost(on bool) {
	e.postEffects.hidden = !on
	e.showPostValues()
}

// ResetPost takes back what [Engine.SetPost] and [Engine.SetPostParam]
// changed: the effects are as in [Config.Post], or in the list that took
// effect since. The level editor calls it when Play stops.
func (e *Engine) ResetPost() {
	set := e.postEffects.active
	for i := range set.list {
		set.list[i].now = postValuesOf(&set.conf[i])
	}
	e.showPostValues()
}
