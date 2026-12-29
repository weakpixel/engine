package assetchange

import (
	"github.com/weakpixel/engine/formats/fxfile"
	"github.com/weakpixel/engine/gfx"
)

// Kind is one or more semantic impacts of an authored asset change.
type Kind uint32

const (
	// Metadata changes labels or other data with no direct live-state meaning.
	Metadata Kind = 1 << iota
	// References changes paths to another asset.
	References
	// Topology changes the number, identity or order of authored items.
	Topology
	// Geometry changes spatial data, hit boxes or layout.
	Geometry
	// Playback changes animation timing or selection defaults.
	Playback
	// Visual changes rendering or particle appearance parameters.
	Visual
	// Simulation changes live simulation parameters that do not require a
	// restart by themselves.
	Simulation
	// Restart changes the cycle contract of live simulation state.
	Restart
	// Content changes authored component or otherwise uncategorized content.
	Content
)

// Item is the impact of one named sub-item, such as an animation clip or
// particle emitter. Its key is stable within the document type.
type Item struct{ Kind Kind }

// Set is the semantic difference between two authored asset documents.
type Set struct {
	Kind  Kind
	Items map[string]Item
}

func (s *Set) add(item string, kind Kind) {
	if kind == 0 {
		return
	}
	if s.Items == nil {
		s.Items = map[string]Item{}
	}
	s.Items[item] = Item{Kind: kind}
	s.Kind |= kind
}

// EffectCycle is the part of a particle emitter that live particles cannot
// follow. It is comparable so the particle runtime can retain it without
// allocating or retaining the whole authored effect.
type EffectCycle struct {
	Duration  float32
	Loop      bool
	Burst     uint16
	Max       uint16
	Shape     gfx.EmitShape
	ShapeSize gfx.Vec2
}

// EffectCycleOf returns the live-particle restart key for an emitter.
func EffectCycleOf(e *fxfile.Emitter) EffectCycle {
	return EffectCycle{e.Duration, e.Loop, e.Burst, e.Max, e.Shape, e.ShapeSize}
}

// Has reports whether k contains every requested impact.
func (k Kind) Has(want Kind) bool { return k&want == want }

// Changed reports whether any semantic change was found.
func (s Set) Changed() bool { return s.Kind != 0 || len(s.Items) != 0 }
