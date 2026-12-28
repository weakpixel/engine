package scriptgame

import (
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/render"
)

// addPost adds the post effects of game.json. They are the first of the
// chain, so the targets of their blooms count before those of main.
func (d *describer) addPost(list []gameconfig.PostEffect) {
	for _, p := range list {
		fx := game.PostEffect{Name: p.Name, Shader: p.Shader, Params: p.Params, Off: p.Off, Final: p.Final}
		if b := p.Bloom; b != nil {
			fx.Bloom = &render.BloomOptions{Threshold: orTiny(b.Threshold), Strength: orTiny(b.Strength), Radius: orTiny(b.Radius)}
			d.targets += bloomTargets
		}
		d.g.post = append(d.g.post, fx)
	}
}

// orTiny returns v for a field of render.BloomOptions, where zero is the
// default: in game.json a zero is zero.
func orTiny(v float32) float32 {
	if v == 0 {
		return 1e-6
	}
	return v
}

// finalPost returns the name of the final post effect of game.json, "" for
// none.
func (d *describer) finalPost() string {
	for _, fx := range d.g.post {
		if fx.Final {
			return fx.Name
		}
	}
	return ""
}
