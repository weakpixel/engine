package fxfile

import "github.com/weakpixel/engine/gfx"

// Apply returns e with every non-nil field of o applied. A nil o returns e.
// It copies the emitter, never writes through o and does not allocate, so
// the particle system calls it for every emitter every tick. Name, Layer,
// Sprite and Shader are never overridden: an instance of an effect cannot
// change them.
func Apply(e Emitter, o *gfx.EmitterOverride) Emitter {
	if o == nil {
		return e
	}
	set(&e.Params, o.Params)
	set(&e.Blend, o.Blend)
	set(&e.Color, o.Color)
	set(&e.EndColor, o.EndColor)
	set(&e.Scale, o.Scale)
	set(&e.EndScale, o.EndScale)
	set(&e.FadeIn, o.FadeIn)
	set(&e.FadeOut, o.FadeOut)
	set(&e.Rate, o.Rate)
	set(&e.Burst, o.Burst)
	set(&e.Duration, o.Duration)
	set(&e.Loop, o.Loop)
	set(&e.Max, o.Max)
	set(&e.Shape, o.Shape)
	set(&e.ShapeSize, o.ShapeSize)
	set(&e.LifeMin, o.LifeMin)
	set(&e.LifeMax, o.LifeMax)
	set(&e.Angle, o.Angle)
	set(&e.Spread, o.Spread)
	set(&e.SpeedMin, o.SpeedMin)
	set(&e.SpeedMax, o.SpeedMax)
	set(&e.Gravity, o.Gravity)
	set(&e.Drag, o.Drag)
	set(&e.SpinMin, o.SpinMin)
	set(&e.SpinMax, o.SpinMax)
	set(&e.RandomRotation, o.RandomRotation)
	set(&e.Local, o.Local)
	return e
}

// OverrideOf returns the override that turns base into edited: a field is
// set when its value differs from base's, so values the user did not touch
// stay "from the effect". Apply(base, &o) equals edited in every overridable
// field. Name, Layer, Sprite and Shader are ignored (see [Apply]).
//
// Values compare exactly. Both emitters should come from the same
// [Decode], so an untouched value is equal bit for bit; an epsilon would
// hide real small edits. It allocates one pointer per differing field and
// is meant for tools, not for the simulation.
func OverrideOf(base, edited Emitter) gfx.EmitterOverride {
	var o gfx.EmitterOverride
	diff(&o.Params, base.Params, edited.Params)
	diff(&o.Blend, base.Blend, edited.Blend)
	diff(&o.Color, base.Color, edited.Color)
	diff(&o.EndColor, base.EndColor, edited.EndColor)
	diff(&o.Scale, base.Scale, edited.Scale)
	diff(&o.EndScale, base.EndScale, edited.EndScale)
	diff(&o.FadeIn, base.FadeIn, edited.FadeIn)
	diff(&o.FadeOut, base.FadeOut, edited.FadeOut)
	diff(&o.Rate, base.Rate, edited.Rate)
	diff(&o.Burst, base.Burst, edited.Burst)
	diff(&o.Duration, base.Duration, edited.Duration)
	diff(&o.Loop, base.Loop, edited.Loop)
	diff(&o.Max, base.Max, edited.Max)
	diff(&o.Shape, base.Shape, edited.Shape)
	diff(&o.ShapeSize, base.ShapeSize, edited.ShapeSize)
	diff(&o.LifeMin, base.LifeMin, edited.LifeMin)
	diff(&o.LifeMax, base.LifeMax, edited.LifeMax)
	diff(&o.Angle, base.Angle, edited.Angle)
	diff(&o.Spread, base.Spread, edited.Spread)
	diff(&o.SpeedMin, base.SpeedMin, edited.SpeedMin)
	diff(&o.SpeedMax, base.SpeedMax, edited.SpeedMax)
	diff(&o.Gravity, base.Gravity, edited.Gravity)
	diff(&o.Drag, base.Drag, edited.Drag)
	diff(&o.SpinMin, base.SpinMin, edited.SpinMin)
	diff(&o.SpinMax, base.SpinMax, edited.SpinMax)
	diff(&o.RandomRotation, base.RandomRotation, edited.RandomRotation)
	diff(&o.Local, base.Local, edited.Local)
	return o
}

// IsZero reports whether o overrides nothing.
func IsZero(o gfx.EmitterOverride) bool { return o == gfx.EmitterOverride{} }

// set stores *o in *dst when o is not nil.
func set[T any](dst, o *T) {
	if o != nil {
		*dst = *o
	}
}

// diff points *dst at a copy of edited when it differs from base.
func diff[T comparable](dst **T, base, edited T) {
	if base != edited {
		*dst = &edited
	}
}
