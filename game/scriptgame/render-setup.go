package scriptgame

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/script"
)

// maxBlend is the last render.Blend a script may name.
const maxBlend = render.BlendErase

// groupConfig is the Go side of engine.GroupConfig: render.GroupOptions
// with the shader as an asset key, loaded when the engine is set up.
type groupConfig struct {
	opts   render.GroupOptions
	clear  gfx.Color
	shader string
}

// passConfig is the Go side of engine.Pass: a render.Pass with the shader
// as an asset key, and how many Extra inputs the script gave.
type passConfig struct {
	pass   render.Pass
	shader string
	extras int
}

var (
	groupConfigType *goscript.Type
	passType        *goscript.Type
	bloomConfigType *goscript.Type
)

func init() {
	groupConfigType = newConfigType("engine.GroupConfig", map[string]field[groupConfig]{
		"From":        layerField(func(g *groupConfig) *int16 { return &g.opts.From }),
		"To":          layerField(func(g *groupConfig) *int16 { return &g.opts.To }),
		"Shader":      stringField(func(g *groupConfig) *string { return &g.shader }),
		"Params":      paramsField(func(g *groupConfig) *[4]float32 { return &g.opts.Params }),
		"Blend":       blendField(func(g *groupConfig) *render.Blend { return &g.opts.Blend }),
		"Clear":       colorField(func(g *groupConfig) *gfx.Color { return &g.clear }),
		"SampleBelow": boolField(func(g *groupConfig) *bool { return &g.opts.SampleBelow }),
		"NoComposite": boolField(func(g *groupConfig) *bool { return &g.opts.NoComposite }),
	})
	passType = newConfigType("engine.Pass", map[string]field[passConfig]{
		"Shader": stringField(func(p *passConfig) *string { return &p.shader }),
		"Params": paramsField(func(p *passConfig) *[4]float32 { return &p.pass.Params }),
		"Off":    boolField(func(p *passConfig) *bool { return &p.pass.Off }),
		"Src":    targetField(func(p *passConfig) *render.TargetID { return &p.pass.Src }),
		"Out":    targetField(func(p *passConfig) *render.TargetID { return &p.pass.Out }),
		"Extra": {
			get: func(p *passConfig) goscript.Value {
				l := goscript.NewList()
				for _, t := range p.pass.Extra[:p.extras] {
					l.Append(goscript.Int(int64(t)))
				}
				return l.Value()
			},
			set: func(p *passConfig, v goscript.Value) error {
				l, ok := v.AsList()
				if !ok {
					return fmt.Errorf("want a list of targets, got %s", v.Kind())
				}
				if l.Len() > len(p.pass.Extra) {
					return fmt.Errorf("has %d targets, the most is %d", l.Len(), len(p.pass.Extra))
				}
				var extra [3]render.TargetID
				for i, x := range l.All() {
					n, ok := x.AsInt()
					if !ok {
						return fmt.Errorf("entry %d: want a target, got %s", i, x.Kind())
					}
					extra[i] = render.TargetID(n)
				}
				p.pass.Extra, p.extras = extra, l.Len()
				return nil
			},
		},
	})
	bloomConfigType = newConfigType("engine.BloomConfig", map[string]field[render.BloomOptions]{
		"Threshold": float32Field(func(b *render.BloomOptions) *float32 { return &b.Threshold }),
		"Strength":  float32Field(func(b *render.BloomOptions) *float32 { return &b.Strength }),
		"Radius":    float32Field(func(b *render.BloomOptions) *float32 { return &b.Radius }),
		"Src":       targetField(func(b *render.BloomOptions) *render.TargetID { return &b.Src }),
	})
}

func blendField[T any](ptr func(*T) *render.Blend) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.Int(int64(*ptr(p))) },
		set: func(p *T, v goscript.Value) error {
			n, ok := v.AsInt()
			if !ok || n < 0 || n > int64(maxBlend) {
				return fmt.Errorf("want a blend mode (engine.BlendNormal, ...), got %s", v)
			}
			*ptr(p) = render.Blend(n)
			return nil
		},
	}
}

// targetField is a post target: an int the describer checks when the pass
// is added, because only then are the groups and targets before it known.
func targetField[T any](ptr func(*T) *render.TargetID) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.Int(int64(*ptr(p))) },
		set: func(p *T, v goscript.Value) error {
			n, ok := v.AsInt()
			if !ok {
				return fmt.Errorf("want a target, got %s", v.Kind())
			}
			*ptr(p) = render.TargetID(n)
			return nil
		},
	}
}

// renderGlobals are the constants of the rendering calls.
func renderGlobals() map[string]goscript.Value {
	g := map[string]goscript.Value{
		"TargetChain":    goscript.Int(int64(render.TargetChain)),
		"TargetFrame":    goscript.Int(int64(render.TargetFrame)),
		"TargetPrevious": goscript.Int(int64(render.TargetPrevious)),
	}
	for name, b := range map[string]render.Blend{
		"BlendNormal": render.BlendNormal, "BlendAdditive": render.BlendAdditive, "BlendMultiply": render.BlendMultiply,
		"BlendScreen": render.BlendScreen, "BlendSubtract": render.BlendSubtract, "BlendLighten": render.BlendLighten,
		"BlendErase": render.BlendErase,
	} {
		g[name] = goscript.Int(int64(b))
	}
	return g
}

// ySortCall is engine.YSort(layer, on).
func (d *describer) ySortCall(c *goscript.Call) error {
	layer, err := layerValue(c.Arg(0))
	if err != nil {
		return fmt.Errorf("argument 1: %w", err)
	}
	on, err := c.Bool(1)
	if err != nil {
		return err
	}
	d.g.steps = append(d.g.steps, func(e *game.Engine) { e.Layers().Set(layer, render.LayerOptions{YSort: on}) })
	return nil
}

// groupCall is engine.Group(engine.GroupConfig{...}). It returns the
// group's post target (render.TargetGroup), the value Pass.Src and
// Pass.Extra take. The group's id is its index among the calls, behind the
// groups of the screen layers, which is the id GroupConfig.Add gives it on a
// new engine.
func (d *describer) groupCall(c *goscript.Call) error {
	if len(c.Args()) == 0 {
		return errors.New("missing argument 1 (engine.GroupConfig)")
	}
	gc, err := configArg[groupConfig](c, groupConfigType, 0)
	if err != nil {
		return err
	}
	o := gc.opts
	if o.From > o.To {
		return fmt.Errorf("From %d is above To %d", o.From, o.To)
	}
	for i, r := range d.groups {
		if o.From <= r.To && r.From <= o.To {
			return fmt.Errorf("layers %d..%d overlap group %d (layers %d..%d)", o.From, o.To, i, r.From, r.To)
		}
	}
	if l, ok := d.screenLayerOn(o.From, o.To); ok {
		return fmt.Errorf("layers %d..%d belong to the screen layer %q of game.json; give that layer an effect instead", o.From, o.To, l)
	}
	// The groups of the screen layers come first.
	id := render.GroupID(d.screenGroups() + len(d.groups))
	d.groups = append(d.groups, o)
	conf := *gc
	d.g.steps = append(d.g.steps, func(e *game.Engine) {
		opts := conf.opts
		opts.Clear = render.ClearColor(conf.clear)
		if conf.shader != "" {
			opts.Shader = render.LoadShader(e.Assets().Global(), conf.shader)
		}
		e.Groups().Add(opts)
	})
	c.Return(goscript.Int(int64(render.TargetGroup(id))))
	return nil
}

// input checks that t names an image a pass can read: the chain, the frame,
// the previous frame, a group or a declared target.
func (d *describer) input(t render.TargetID) error {
	switch {
	case t == render.TargetChain, t == render.TargetFrame, t == render.TargetPrevious:
		return nil
	case t > 0 && int(t) <= d.targets:
		return nil
	case t < render.TargetPrevious && int(render.TargetGroup(0)-t) < d.screenGroups()+len(d.groups):
		return nil
	}
	return fmt.Errorf("target %d is not engine.TargetChain, TargetFrame, TargetPrevious, a group from engine.Group or a target from engine.PostTarget before it", t)
}

// output checks that t names an image a pass can write: the chain or a
// declared target.
func (d *describer) output(t render.TargetID) error {
	if t == render.TargetChain || t > 0 && int(t) <= d.targets {
		return nil
	}
	return fmt.Errorf("Out %d is not engine.TargetChain or a target from engine.PostTarget before it", t)
}

// passArg reads and checks the engine.Pass of argument 0.
func (d *describer) passArg(c *goscript.Call) (passConfig, error) {
	if len(c.Args()) == 0 {
		return passConfig{}, errors.New("missing argument 1 (engine.Pass)")
	}
	pc, err := configArg[passConfig](c, passType, 0)
	if err != nil {
		return passConfig{}, err
	}
	if pc.shader == "" {
		return passConfig{}, errors.New("the pass has no Shader")
	}
	p := pc.pass
	if err := d.input(p.Src); err != nil {
		return passConfig{}, fmt.Errorf("Src: %w", err)
	}
	for i, t := range p.Extra[:pc.extras] {
		if err := d.input(t); err != nil {
			return passConfig{}, fmt.Errorf("Extra entry %d: %w", i, err)
		}
	}
	if err := d.output(p.Out); err != nil {
		return passConfig{}, err
	}
	if p.Out != render.TargetChain && (p.Out == p.Src || p.Out == p.Extra[0] || p.Out == p.Extra[1] || p.Out == p.Extra[2]) {
		return passConfig{}, fmt.Errorf("the pass reads its own Out %d", p.Out)
	}
	return *pc, nil
}

// postPassCall is engine.PostPass(engine.Pass{...}): a pass appended to
// the post chain. Passes run in the order of the calls.
func (d *describer) postPassCall(c *goscript.Call) error {
	pc, err := d.passArg(c)
	if err != nil {
		return err
	}
	d.g.steps = append(d.g.steps, func(e *game.Engine) {
		p := pc.pass
		p.Shader = render.LoadShader(e.Assets().Global(), pc.shader)
		post := e.Post()
		post.Passes = append(post.Passes, p)
	})
	return nil
}

// finalPassCall is engine.FinalPass(engine.Pass{...}): the pass at window
// resolution (PostChain.Final). It reads the frame; Src, Extra and Out do
// not apply.
func (d *describer) finalPassCall(c *goscript.Call) error {
	if name := d.finalPost(); name != "" {
		d.conflicts = append(d.conflicts, fmt.Errorf("%s: engine.FinalPass: %s defines the final pass %q too; keep one of them", c.Pos(), d.config.PostPos(name), name))
		return nil
	}
	if d.final {
		return errors.New("called twice: the chain has one final pass")
	}
	pc, err := d.passArg(c)
	if err != nil {
		return err
	}
	if pc.pass.Src != render.TargetChain || pc.extras > 0 || pc.pass.Out != render.TargetChain {
		return errors.New("the final pass reads the frame: Src, Extra and Out do not apply")
	}
	d.final = true
	d.g.steps = append(d.g.steps, func(e *game.Engine) {
		p := pc.pass
		p.Shader = render.LoadShader(e.Assets().Global(), pc.shader)
		e.Post().Final = &p
	})
	return nil
}

// postTargetCall is engine.PostTarget(scale): an offscreen image passes
// write with Out and read with Src or Extra. It returns its target.
func (d *describer) postTargetCall(c *goscript.Call) error {
	scale, err := c.Int(0)
	if err != nil {
		return err
	}
	if scale < 1 || scale > 16 {
		return fmt.Errorf("argument 1: scale %d is not in 1..16 (1 is the screen size, 2 half)", scale)
	}
	d.targets++
	d.g.steps = append(d.g.steps, func(e *game.Engine) { e.Post().AddTarget(render.Target{Scale: int(scale)}) })
	c.Return(goscript.Int(int64(d.targets)))
	return nil
}

// bloomTargets are the targets of a bloom: half, quarter and scratch (see
// PostChain.AddBloom).
const bloomTargets = 3

// bloomCall is engine.Bloom(engine.BloomConfig{...}): the engine's bloom
// passes appended to the chain (PostChain.AddBloom), which declares three
// targets of its own.
func (d *describer) bloomCall(c *goscript.Call) error {
	opts, err := configArg[render.BloomOptions](c, bloomConfigType, 0)
	if err != nil {
		return err
	}
	if err := d.input(opts.Src); err != nil {
		return fmt.Errorf("Src: %w", err)
	}
	d.targets += bloomTargets
	conf := *opts
	d.g.steps = append(d.g.steps, func(e *game.Engine) { e.Post().AddBloom(conf) })
	return nil
}

// postFadeCall is engine.PostFade(color): the fade color the chain starts
// with (PostChain.Fade); a zero alpha is no fade.
func (d *describer) postFadeCall(c *goscript.Call) error {
	col, ok := script.AsColor(c.Arg(0))
	if !ok {
		return fmt.Errorf("argument 1: want a Color (rgb or rgba), got %s", c.Arg(0).Kind())
	}
	d.g.steps = append(d.g.steps, func(e *game.Engine) { e.Post().Fade = col })
	return nil
}
