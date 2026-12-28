package room

import (
	"fmt"
	"slices"
)

// registry holds the transitions of a director by name, in the order of
// their first registration.
type registry struct {
	names  []string
	byName map[string]registered
}

// registered is a transition with its own durations; a negative one means
// that of Config.
type registered struct {
	Transition
	out, in float32
}

func (g *registry) add(name string, t registered) {
	if g.byName == nil {
		g.byName = map[string]registered{}
	}
	if _, ok := g.byName[name]; !ok {
		g.names = append(g.names, name)
	}
	g.byName[name] = t
}

// Register makes t available under name for Exit.Transition, With and
// Config.Default, replacing an earlier one of that name. It takes the time
// of Config.Out and Config.In. "fade" and "cut" are registered by Install.
func (r *Rooms) Register(name string, t Transition) { r.RegisterTimed(name, t, -1, -1) }

// RegisterTimed is [Rooms.Register] for a transition with its own durations
// of covering and uncovering, in seconds: zero is instant, a negative one
// takes that of Config. Seconds of a GoTo call still wins. The built-in "cut"
// has 0 and 0.
func (r *Rooms) RegisterTimed(name string, t Transition, out, in float32) {
	r.transitions.add(name, registered{Transition: t, out: out, in: in})
}

// Transitions returns the names of the registered transitions, in the order
// they were first registered, which starts with "fade" and "cut". It
// allocates a new slice.
func (r *Rooms) Transitions() []string { return slices.Clone(r.transitions.names) }

// DefaultTransition returns the name of the transition that exits and GoTo
// calls without one take: Config.Default, or "fade".
func (r *Rooms) DefaultTransition() string {
	if r.cfg.Default == "" {
		return "fade"
	}
	return r.cfg.Default
}

// transition returns the registered transition name, the default for "",
// and the default (reporting once) for an unknown name.
func (r *Rooms) transition(name string) registered {
	def := r.DefaultTransition()
	if name == "" {
		name = def
	}
	if t, ok := r.transitions.byName[name]; ok {
		return t
	}
	r.reportOnce("transition "+name, fmt.Errorf("room: unknown transition %q, using %q", name, def))
	if t, ok := r.transitions.byName[def]; ok {
		return t
	}
	return r.transitions.byName["fade"]
}

// seconds returns how long t covers and uncovers when the GoTo call does
// not say.
func (r *Rooms) seconds(t registered) (out, in float32) {
	return duration(t.out, r.cfg.Out, DefaultOut), duration(t.in, r.cfg.In, DefaultIn)
}

// duration returns own, or when it is negative the configured one, whose
// zero means def and whose negative values mean none.
func duration(own, config, def float32) float32 {
	switch {
	case own >= 0:
		return own
	case config == 0:
		return def
	}
	return max(config, 0)
}
