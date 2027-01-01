package scriptgame

import (
	"errors"
	"fmt"
	"time"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/sound"
	"github.com/weakpixel/engine/runtime/speech"
	"github.com/weakpixel/engine/xmath"
)

// followModes are the camera.FollowMode values, by the name of their
// engine constant.
var followModes = map[string]camera.FollowMode{
	"FollowDefault":   camera.FollowDefault,
	"FollowSmooth":    camera.FollowSmooth,
	"FollowDeadZone":  camera.FollowDeadZone,
	"FollowSpring":    camera.FollowSpring,
	"FollowLookAhead": camera.FollowLookAhead,
}

// buses are the predefined mixer buses, by the name of their engine
// constant. Buses up to sound.NumBuses-1 are free for the game.
var buses = map[string]sound.Bus{
	"BusSFX": sound.BusSFX, "BusMusic": sound.BusMusic, "BusUI": sound.BusUI, "BusVoice": sound.BusVoice,
}

var (
	speechConfigType *goscript.Type
	cameraConfigType *goscript.Type
	shakeConfigType  *goscript.Type
	rectType         *goscript.Type
)

func init() {
	speechConfigType = newConfigType("engine.SpeechConfig", map[string]field[speech.Config]{
		"Bus": {
			get: func(c *speech.Config) goscript.Value { return goscript.Int(int64(c.Bus)) },
			set: func(c *speech.Config, v goscript.Value) (err error) { c.Bus, err = busValue(v); return },
		},
		"Volume": float32Field(func(c *speech.Config) *float32 { return &c.Volume }),
		"Voices": intField(func(c *speech.Config) *int { return &c.Voices }),
		"Buffer": secondsField(func(c *speech.Config) *time.Duration { return &c.Buffer }),
	})
	shakeConfigType = newConfigType("engine.ShakeConfig", map[string]field[camera.Shake]{
		"MaxOffset": vec2Field(func(s *camera.Shake) *xmath.Vec2 { return &s.MaxOffset }),
		"MaxAngle":  float32Field(func(s *camera.Shake) *float32 { return &s.MaxAngle }),
		"Frequency": float32Field(func(s *camera.Shake) *float32 { return &s.Frequency }),
		"Decay":     float32Field(func(s *camera.Shake) *float32 { return &s.Decay }),
		"Exponent":  float32Field(func(s *camera.Shake) *float32 { return &s.Exponent }),
		"InBounds":  boolField(func(s *camera.Shake) *bool { return &s.InBounds }),
		"Off":       boolField(func(s *camera.Shake) *bool { return &s.Off }),
	})
	rectType = newConfigType("Rect", map[string]field[xmath.Rect]{
		"Min": vec2Field(func(r *xmath.Rect) *xmath.Vec2 { return &r.Min }),
		"Max": vec2Field(func(r *xmath.Rect) *xmath.Vec2 { return &r.Max }),
	})
	// engine.CameraConfig flattens the parts of camera.Rig into fields,
	// named after the part: SmoothTime is Rig.Smooth.Time.
	cameraConfigType = newConfigType("engine.CameraConfig", map[string]field[camera.Rig]{
		"Mode": {
			get: func(r *camera.Rig) goscript.Value { return goscript.String(string(r.Mode)) },
			set: func(r *camera.Rig, v goscript.Value) error {
				s, ok := v.AsString()
				if !ok || s != "" && !validMode(camera.FollowMode(s)) {
					return fmt.Errorf("want a follow mode (engine.FollowDefault, FollowSmooth, FollowDeadZone, FollowSpring, FollowLookAhead), got %s", v)
				}
				r.Mode = camera.FollowMode(s)
				return nil
			},
		},
		"SmoothTime":        secondsField(func(r *camera.Rig) *time.Duration { return &r.Smooth.Time }),
		"DeadZone":          vec2Field(func(r *camera.Rig) *xmath.Vec2 { return &r.DeadZone.HalfSize }),
		"DeadZoneOn":        boolField(func(r *camera.Rig) *bool { return &r.DeadZone.On }),
		"SpringFrequency":   float32Field(func(r *camera.Rig) *float32 { return &r.Spring.Frequency }),
		"SpringDamping":     float32Field(func(r *camera.Rig) *float32 { return &r.Spring.Damping }),
		"LookAheadOn":       boolField(func(r *camera.Rig) *bool { return &r.LookAhead.On }),
		"LookAheadDistance": float32Field(func(r *camera.Rig) *float32 { return &r.LookAhead.Distance }),
		"LookAheadTime":     secondsField(func(r *camera.Rig) *time.Duration { return &r.LookAhead.Time }),
		"LookAheadMinSpeed": float32Field(func(r *camera.Rig) *float32 { return &r.LookAhead.MinSpeed }),
		"Bounds":            nestedField(rectType, func(r *camera.Rig) *xmath.Rect { return &r.Bounds }),
		"TeleportDistance":  float32Field(func(r *camera.Rig) *float32 { return &r.TeleportDistance }),
		"Shake":             nestedField(shakeConfigType, func(r *camera.Rig) *camera.Shake { return &r.Shake }),
	})
}

// validMode reports whether m is one of the follow modes.
func validMode(m camera.FollowMode) bool {
	for _, known := range followModes {
		if m == known {
			return true
		}
	}
	return false
}

// audioCameraGlobals are the constants of the audio and camera calls.
func audioCameraGlobals() map[string]goscript.Value {
	g := map[string]goscript.Value{}
	for name, b := range buses {
		g[name] = goscript.Int(int64(b))
	}
	for name, m := range followModes {
		g[name] = goscript.String(string(m))
	}
	return g
}

// busValue reads a mixer bus.
func busValue(v goscript.Value) (sound.Bus, error) {
	n, ok := v.AsInt()
	if !ok {
		return 0, fmt.Errorf("want a bus (engine.BusSFX, BusMusic, BusUI, BusVoice or an int), got %s", v.Kind())
	}
	if n < 0 || n >= sound.NumBuses {
		return 0, fmt.Errorf("bus %d is not in 0..%d", n, sound.NumBuses-1)
	}
	return sound.Bus(n), nil
}

// rectCall is rect(x, y, w, h), the rectangle of a corner and a size.
func rectCall(c *goscript.Call) error {
	var f [4]float32
	for i := range f {
		x, err := c.Float(i)
		if err != nil {
			return err
		}
		f[i] = float32(x)
	}
	r := xmath.RectXYWH(f[0], f[1], f[2], f[3])
	c.Return(goscript.HostValue(rectType, &r))
	return nil
}

// speechCall is engine.Speech() and engine.Speech(engine.SpeechConfig{...}).
func (d *describer) speechCall(c *goscript.Call) error {
	if d.speech {
		return errors.New("called twice")
	}
	cfg, err := configArg[speech.Config](c, speechConfigType, 0)
	if err != nil {
		return err
	}
	if cfg.Volume < 0 || cfg.Voices < 0 || cfg.Buffer < 0 {
		return errors.New("Volume, Voices and Buffer must not be negative")
	}
	d.speech = true
	conf := *cfg
	d.g.steps = append(d.g.steps, func(e *game.Engine) {
		conf := conf
		conf.OnError = d.g.onError
		speech.Install(e, conf)
	})
	return nil
}

// cameraRigCall is engine.CameraRig(engine.CameraConfig{...}): the follow
// camera's settings the game starts with. The rig's state (shake, follow
// position) is not touched.
func (d *describer) cameraRigCall(c *goscript.Call) error {
	if d.camera {
		return errors.New("called twice")
	}
	if len(c.Args()) == 0 {
		return errors.New("missing argument 1 (engine.CameraConfig)")
	}
	cfg, err := configArg[camera.Rig](c, cameraConfigType, 0)
	if err != nil {
		return err
	}
	d.camera = true
	conf := cfg
	d.g.steps = append(d.g.steps, func(e *game.Engine) {
		r := e.CameraRig()
		r.Mode, r.Smooth, r.DeadZone, r.Spring, r.LookAhead = conf.Mode, conf.Smooth, conf.DeadZone, conf.Spring, conf.LookAhead
		r.Bounds, r.TeleportDistance, r.Shake = conf.Bounds, conf.TeleportDistance, conf.Shake
	})
	return nil
}

// nonNegative reads argument i as a number that is not negative.
func nonNegative(c *goscript.Call, i int) (float32, error) {
	v, err := c.Float(i)
	if err != nil {
		return 0, err
	}
	if v < 0 {
		return 0, fmt.Errorf("argument %d: %v is negative", i+1, v)
	}
	return float32(v), nil
}

// volumeCall is engine.Volume(bus, v).
func (d *describer) volumeCall(c *goscript.Call) error {
	bus, err := busValue(c.Arg(0))
	if err != nil {
		return fmt.Errorf("argument 1: %w", err)
	}
	v, err := nonNegative(c, 1)
	if err != nil {
		return err
	}
	d.g.steps = append(d.g.steps, func(e *game.Engine) { e.Mixer().SetVolume(bus, v) })
	return nil
}

// masterCall is engine.Master(v).
func (d *describer) masterCall(c *goscript.Call) error {
	v, err := nonNegative(c, 0)
	if err != nil {
		return err
	}
	d.g.steps = append(d.g.steps, func(e *game.Engine) { e.Mixer().SetMaster(v) })
	return nil
}

// timeScaleCall is engine.TimeScale(v).
func (d *describer) timeScaleCall(c *goscript.Call) error {
	v, err := nonNegative(c, 0)
	if err != nil {
		return err
	}
	d.g.steps = append(d.g.steps, func(e *game.Engine) { e.SetTimeScale(v) })
	return nil
}
