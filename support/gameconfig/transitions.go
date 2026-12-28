package gameconfig

import (
	"encoding/json"
	"slices"
	"strings"
)

// BuiltinTransitions are the transitions every game has, so a file cannot
// define one of these names.
var BuiltinTransitions = []string{"fade", "cut"}

// Transition is one entry of "transitions": a room transition drawn by a
// post shader.
type Transition struct {
	// Name is what exits and scripts choose the transition by.
	Name string `json:"name"`
	// Shader is the asset key of the *.kage file.
	Shader string `json:"shader"`
	// Out and In are the seconds it covers and uncovers the screen, 0 for at
	// once; nil takes the game's default.
	Out *float32 `json:"out,omitempty"`
	In  *float32 `json:"in,omitempty"`
}

// TransitionPos returns where the file defines the transition name, as
// "name:line:col", or "" when it does not.
func (c *Config) TransitionPos(name string) string { return c.pos[transitionKey(name)] }

func transitionKey(name string) string { return "transitions[" + name + "]" }

// transitions reads the list and reports every problem of it at the entry
// that has it.
func transitions(p *parser, raw json.RawMessage) error {
	items, err := decode[[]json.RawMessage](raw)
	if err != nil {
		return err
	}
	p.c.Transitions = make([]Transition, 0, len(items))
	return entries(raw, items, "a name and a shader", func(i, offset int, t Transition, add addProblem) {
		switch {
		case t.Name == "":
			add(`entry %d: "name" is missing`, i)
		case slices.Contains(BuiltinTransitions, t.Name):
			add("%q is built in", t.Name)
		case p.c.TransitionPos(t.Name) != "":
			add("%q is listed twice", t.Name)
		}
		switch {
		case t.Shader == "":
			add(`%q: "shader" is missing`, t.Name)
		case !strings.HasSuffix(t.Shader, ".kage"):
			add("%q: %q is not a shader: want a .kage asset key", t.Name, t.Shader)
		}
		for _, time := range []struct {
			key     string
			seconds *float32
		}{{"out", t.Out}, {"in", t.In}} {
			if time.seconds != nil && *time.seconds < 0 {
				add("%q: %s: %v is less than 0", t.Name, time.key, *time.seconds)
			}
		}
		p.c.pos[transitionKey(t.Name)] = position(p.name, p.text, p.value+offset)
		p.c.Transitions = append(p.c.Transitions, t)
	})
}
