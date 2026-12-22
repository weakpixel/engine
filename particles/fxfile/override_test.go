package fxfile

import (
	"testing"

	"github.com/weakpixel/engine/gfx"
)

// allOverridden sets every field of an override to a value that differs
// from the zero emitter.
func allOverridden() gfx.EmitterOverride {
	return gfx.EmitterOverride{
		Params:         gfx.Override([4]float32{1, 2, 3, 4}),
		Blend:          gfx.Override(gfx.BlendAdditive),
		Color:          gfx.Override(gfx.Color(0x11223344)),
		EndColor:       gfx.Override(gfx.Color(0x55667788)),
		Scale:          gfx.Override[float32](2),
		EndScale:       gfx.Override[float32](3),
		FadeIn:         gfx.Override[float32](0.1),
		FadeOut:        gfx.Override[float32](0.2),
		Rate:           gfx.Override[float32](30),
		Burst:          gfx.Override[uint16](7),
		Duration:       gfx.Override[float32](4),
		Loop:           gfx.Override(true),
		Max:            gfx.Override[uint16](99),
		Shape:          gfx.Override(gfx.EmitRect),
		ShapeSize:      gfx.Override(gfx.Vec2{X: 5, Y: 6}),
		LifeMin:        gfx.Override[float32](1),
		LifeMax:        gfx.Override[float32](2),
		Angle:          gfx.Override[float32](0.5),
		Spread:         gfx.Override[float32](0.6),
		SpeedMin:       gfx.Override[float32](10),
		SpeedMax:       gfx.Override[float32](20),
		Gravity:        gfx.Override(gfx.Vec2{X: 1, Y: 9}),
		Drag:           gfx.Override[float32](0.3),
		SpinMin:        gfx.Override[float32](-1),
		SpinMax:        gfx.Override[float32](1),
		RandomRotation: gfx.Override(true),
		Local:          gfx.Override(true),
	}
}

func TestApplyEveryField(t *testing.T) {
	o := allOverridden()
	base := Emitter{Name: "n", Layer: 3, Sprite: "a.png", Shader: "s.kage"}
	got := Apply(base, &o)
	want := Emitter{
		Name: "n", Layer: 3, Sprite: "a.png", Shader: "s.kage",
		Params: [4]float32{1, 2, 3, 4}, Blend: gfx.BlendAdditive, Color: 0x11223344, EndColor: 0x55667788,
		Scale: 2, EndScale: 3, FadeIn: 0.1, FadeOut: 0.2, Rate: 30, Burst: 7, Duration: 4, Loop: true, Max: 99,
		Shape: gfx.EmitRect, ShapeSize: gfx.Vec2{X: 5, Y: 6}, LifeMin: 1, LifeMax: 2, Angle: 0.5, Spread: 0.6,
		SpeedMin: 10, SpeedMax: 20, Gravity: gfx.Vec2{X: 1, Y: 9}, Drag: 0.3, SpinMin: -1, SpinMax: 1,
		RandomRotation: true, Local: true,
	}
	if got != want {
		t.Errorf("Apply = %+v\nwant   %+v", got, want)
	}
}

func TestApplyNilAndPartial(t *testing.T) {
	base := Emitter{Rate: 16, Color: 0xff0000ff, Shape: gfx.EmitCircle, Loop: true}
	if got := Apply(base, nil); got != base {
		t.Errorf("Apply(nil) = %+v, want the emitter unchanged", got)
	}
	got := Apply(base, &gfx.EmitterOverride{Rate: gfx.Override[float32](30), Loop: gfx.Override(false)})
	if got.Rate != 30 || got.Loop || got.Color != 0xff0000ff || got.Shape != gfx.EmitCircle {
		t.Errorf("partial override wrong: %+v", got)
	}
	if base.Rate != 16 || !base.Loop {
		t.Errorf("the base was written through: %+v", base)
	}
}

func TestOverrideOf(t *testing.T) {
	base := Emitter{Name: "a", Rate: 16, Color: 0xff0000ff, Gravity: gfx.Vec2{Y: 9}, Loop: true}

	t.Run("equal emitters override nothing", func(t *testing.T) {
		if o := OverrideOf(base, base); !IsZero(o) {
			t.Errorf("OverrideOf(e, e) = %+v, want zero", o)
		}
	})
	t.Run("exactly the changed fields", func(t *testing.T) {
		edited := base
		edited.Rate, edited.Loop = 30, false
		o := OverrideOf(base, edited)
		if o.Rate == nil || *o.Rate != 30 || o.Loop == nil || *o.Loop {
			t.Fatalf("Rate and Loop not set: %+v", o)
		}
		o.Rate, o.Loop = nil, nil
		if !IsZero(o) {
			t.Errorf("other fields are set: %+v", o)
		}
	})
	t.Run("name layer sprite shader are ignored", func(t *testing.T) {
		edited := base
		edited.Name, edited.Layer, edited.Sprite, edited.Shader = "b", 5, "x.png", "y.kage"
		if o := OverrideOf(base, edited); !IsZero(o) {
			t.Errorf("ignored fields produced %+v", o)
		}
	})
	t.Run("round trip", func(t *testing.T) {
		o := allOverridden()
		edited := Apply(base, &o)
		back := OverrideOf(base, edited)
		if got := Apply(base, &back); got != edited {
			t.Errorf("Apply(base, OverrideOf(base, edited)) = %+v\nwant %+v", got, edited)
		}
	})
	t.Run("a value the override sets back to the file's is not an override", func(t *testing.T) {
		o := gfx.EmitterOverride{Rate: gfx.Override[float32](30)}
		edited := Apply(base, &o)
		edited.Rate = base.Rate
		if got := OverrideOf(base, edited); !IsZero(got) {
			t.Errorf("OverrideOf = %+v, want zero", got)
		}
	})
}

func TestApplyAllocs(t *testing.T) {
	o := allOverridden()
	base := Emitter{Rate: 16}
	var sink Emitter
	if n := testing.AllocsPerRun(100, func() { sink = Apply(base, &o) }); n != 0 {
		t.Errorf("Apply allocates %v times", n)
	}
	if n := testing.AllocsPerRun(100, func() { sink = Apply(base, nil) }); n != 0 {
		t.Errorf("Apply(nil) allocates %v times", n)
	}
	_ = sink
}
