package game

import (
	"errors"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/render"
)

// PostEffect is an effect over the finished picture, screen layers included
// ([Config.Post]). It has a Shader or a Bloom.
type PostEffect struct {
	// Name is what [Engine.SetPost] and scripts call it by.
	Name string
	// Shader is the asset key of a Kage shader, which runs as the Shader of
	// a [render.Pass]. It loads into the global scope. Until it is loaded the
	// effect does nothing.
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
		case p.Final && p.Bloom != nil:
			add("a bloom cannot be final")
		case p.Final && i != len(list)-1:
			add("only the last effect can be final")
		}
	}
	return errors.Join(errs...)
}

// postEffect is an installed [PostEffect]. first is the index of its first
// pass in the chain; bloom is set for a Bloom and final for a Final one,
// which has no index.
type postEffect struct {
	conf  PostEffect
	off   bool
	first int
	bloom render.Bloom
	opts  render.BloomOptions // of the bloom, now
	final *render.Pass
}

// postEffects are the effects of [Config.Post], the first passes of the
// chain.
type postEffects struct {
	list []postEffect
	// hidden switches all of them off, whatever each one says.
	hidden bool
}

// installPost adds the effects of Config.Post to the empty chain.
func (e *Engine) installPost() {
	if err := CheckPostEffects(e.cfg.Post); err != nil {
		panic(fmt.Sprintf("game: Config.Post: %v", err))
	}
	for _, conf := range e.cfg.Post {
		fx := postEffect{conf: conf, off: conf.Off, first: len(e.post.Passes)}
		if conf.Bloom != nil {
			fx.opts = bloomOf(conf)
			fx.bloom = e.post.AddBloom(fx.opts)
		} else {
			pass := render.Pass{Shader: render.LoadShader(e.assets.Global(), conf.Shader), Params: conf.Params}
			if conf.Final {
				fx.final = &pass
				e.post.Final = &pass
			} else {
				e.post.Passes = append(e.post.Passes, pass)
			}
		}
		e.postEffects.list = append(e.postEffects.list, fx)
	}
	e.switchPost()
}

// bloomOf returns the options of the bloom of conf.
func bloomOf(conf PostEffect) render.BloomOptions {
	o := conf.Bloom.WithDefaults()
	o.Src = render.TargetChain
	return o
}

// pass returns the pass of an effect with a shader.
func (fx *postEffect) pass(chain *render.PostChain) *render.Pass {
	if fx.final != nil {
		return fx.final
	}
	return &chain.Passes[fx.first]
}

// switchPost writes what is on and off into the chain.
func (e *Engine) switchPost() {
	for i := range e.postEffects.list {
		fx := &e.postEffects.list[i]
		off := fx.off || e.postEffects.hidden
		if fx.conf.Bloom != nil {
			fx.bloom.SetOff(e.post, off)
		} else {
			fx.pass(e.post).Off = off
		}
	}
}

// postEffect returns the effect name, or panics as method.
func (e *Engine) postEffect(method, name string) *postEffect {
	i := slices.IndexFunc(e.postEffects.list, func(fx postEffect) bool { return fx.conf.Name == name })
	if i < 0 {
		panic(fmt.Sprintf("game: %s: unknown post effect %q", method, name))
	}
	return &e.postEffects.list[i]
}

// HasPost reports whether [Config.Post] has an effect name.
func (e *Engine) HasPost(name string) bool {
	return slices.ContainsFunc(e.postEffects.list, func(fx postEffect) bool { return fx.conf.Name == name })
}

// SetPost switches the effect name of [Config.Post] on or off, for a menu
// that lets the player turn the scanlines off. It lasts until it is called
// again. It allocates nothing.
//
// It panics with `game: SetPost: unknown post effect "<name>"`.
func (e *Engine) SetPost(name string, on bool) {
	e.postEffect("SetPost", name).off = !on
	e.switchPost()
}

// PostOn reports whether the effect name is switched on. It panics as
// [Engine.SetPost] does.
func (e *Engine) PostOn(name string) bool { return !e.postEffect("PostOn", name).off }

// SetPostParam sets number i of the effect name of [Config.Post]: of the
// Params of its shader (0 is Params.x, 3 is Params.w), or of a bloom the
// threshold (0), the strength (1) or the radius (2). It lasts until it is set
// again. It allocates nothing.
//
// It panics with `game: SetPostParam: ` and `unknown post effect "<name>"` or
// `param <i> is not in 0..3`.
func (e *Engine) SetPostParam(name string, i int, v float32) {
	const method = "SetPostParam"
	fx := e.postEffect(method, name)
	checkParam(method, i)
	if fx.conf.Bloom == nil {
		fx.pass(e.post).Params[i] = v
		return
	}
	switch i {
	case 0:
		fx.opts.Threshold = notDefault(v)
	case 1:
		fx.opts.Strength = notDefault(v)
	case 2:
		fx.opts.Radius = notDefault(v)
	}
	fx.bloom.Set(e.post, fx.opts)
}

// notDefault returns v as a field of render.BloomOptions, where a zero is not
// zero but the default.
func notDefault(v float32) float32 {
	if v == 0 {
		return 1e-6
	}
	return v
}

// PostParam returns the number [Engine.SetPostParam] sets, to ease from it; 0
// for number 3 of a bloom. It panics as SetPostParam does.
func (e *Engine) PostParam(name string, i int) float32 {
	const method = "PostParam"
	fx := e.postEffect(method, name)
	checkParam(method, i)
	if fx.conf.Bloom == nil {
		return fx.pass(e.post).Params[i]
	}
	return [4]float32{fx.opts.Threshold, fx.opts.Strength, fx.opts.Radius}[i]
}

// ShowPost shows or hides all effects of [Config.Post] at once and keeps
// what each one is switched to. The level editor hides them while a document
// is edited. Passes that code adds to [Engine.Post] are not touched.
func (e *Engine) ShowPost(on bool) {
	e.postEffects.hidden = !on
	e.switchPost()
}

// ResetPost takes back what [Engine.SetPost] and [Engine.SetPostParam]
// changed. The level editor calls it when Play stops.
func (e *Engine) ResetPost() {
	for i := range e.postEffects.list {
		fx := &e.postEffects.list[i]
		fx.off = fx.conf.Off
		if fx.conf.Bloom != nil {
			fx.opts = bloomOf(fx.conf)
			fx.bloom.Set(e.post, fx.opts)
		} else {
			fx.pass(e.post).Params = fx.conf.Params
		}
	}
	e.switchPost()
}
