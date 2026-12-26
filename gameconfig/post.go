package gameconfig

import (
	"encoding/json"
	"strings"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// PostEffect is one entry of "post": an effect over the finished picture. It
// has a Shader or a Bloom.
type PostEffect struct {
	// Name is what scripts call the effect by.
	Name string `json:"name"`
	// Shader is the asset key of the *.kage file, "" for a bloom.
	Shader string `json:"shader,omitempty"`
	// Params are the numbers the shader reads.
	Params [4]float32 `json:"params,omitzero"`
	// Bloom lets the bright parts of the picture glow, nil for a shader. Its
	// fields, defaults and ranges are those of a layer's glow.
	Bloom *worldfile.Glow `json:"bloom,omitempty"`
	// Off starts the effect switched off.
	Off bool `json:"off,omitempty"`
	// Final runs the shader at the resolution of the window. Only the last
	// effect can be final.
	Final bool `json:"final,omitempty"`
}

// PostPos returns where the file defines the post effect name, as
// "name:line:col", or "" when it does not.
func (c *Config) PostPos(name string) string { return c.pos[postKey(name)] }

func postKey(name string) string { return "post[" + name + "]" }

// post reads the list and reports every problem of it at the entry that has
// it.
func post(p *parser, raw json.RawMessage) error {
	items, err := decode[[]json.RawMessage](raw)
	if err != nil {
		return err
	}
	p.c.Post = make([]PostEffect, 0, len(items))
	return entries(raw, items, "a name and a shader or a bloom", func(i, offset int, fx PostEffect, add addProblem) {
		switch {
		case fx.Name == "":
			add(`entry %d: "name" is missing`, i)
		case p.c.PostPos(fx.Name) != "":
			add("%q is listed twice", fx.Name)
		}
		switch {
		case fx.Shader == "" && fx.Bloom == nil:
			add(`%q: "shader" or "bloom" is missing`, fx.Name)
		case fx.Shader != "" && fx.Bloom != nil:
			add(`%q: "shader" and "bloom" are two effects: give each an entry`, fx.Name)
		case fx.Shader != "" && !strings.HasSuffix(fx.Shader, ".kage"):
			add("%q: %q is not a shader: want a .kage asset key", fx.Name, fx.Shader)
		}
		if fx.Bloom != nil {
			for _, err := range problems((&worldfile.Effect{Glow: fx.Bloom}).Check()) {
				add("%q: %s", fx.Name, strings.Replace(err.Error(), "glow", "bloom", 1))
			}
		}
		switch {
		case fx.Final && fx.Bloom != nil:
			add("%q: a bloom cannot be final", fx.Name)
		case fx.Final && i != len(items)-1:
			add("%q: only the last effect can be final", fx.Name)
		}
		p.c.pos[postKey(fx.Name)] = position(p.name, p.text, p.value+offset)
		p.c.Post = append(p.c.Post, fx)
	})
}
