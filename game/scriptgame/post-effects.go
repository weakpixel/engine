package scriptgame

import (
	"encoding/json"
	"errors"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/support/gameconfig"
)

// addPost adds the post effects of game.json. They run before the passes of
// main, in a chain with targets of its own (render.PostChain.Before).
func (d *describer) addPost(list []gameconfig.PostEffect) {
	d.g.post = append(d.g.post, postEffects(list)...)
}

// ParsePost reads a list of post effects written like "post" of game.json, for
// [game.Engine.ReconfigurePost]. It reports every problem of the list at once,
// each as post:line:col within {"post": list}.
func ParsePost(list []byte) ([]game.PostEffect, error) {
	if len(list) == 0 {
		return nil, errors.New("post: no list")
	}
	text, err := json.Marshal(map[string]json.RawMessage{"post": list})
	if err != nil {
		return nil, err
	}
	c, err := gameconfig.Parse("post", text)
	if err != nil {
		return nil, err
	}
	return postEffects(c.Post), nil
}

// postEffects returns the effects of game.json as the engine takes them.
func postEffects(list []gameconfig.PostEffect) []game.PostEffect {
	out := make([]game.PostEffect, 0, len(list))
	for _, p := range list {
		fx := game.PostEffect{Name: p.Name, Shader: p.Shader, Params: p.Params, Off: p.Off, Final: p.Final}
		if b := p.Bloom; b != nil {
			fx.Bloom = &render.BloomOptions{Threshold: orTiny(b.Threshold), Strength: orTiny(b.Strength), Radius: orTiny(b.Radius)}
		}
		out = append(out, fx)
	}
	return out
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
