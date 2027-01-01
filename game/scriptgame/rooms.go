package scriptgame

import (
	"errors"
	"fmt"
	"go/token"
	"slices"
	"strings"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/support/gameconfig"
)

// funcRef is what engine.Func(lib, name) returns: a function of a script
// library, named in game.gs and looked up when the engine calls it, since
// main runs before any library is loaded. pos is the engine.Func call, for
// the error when the library or the function is not there.
type funcRef struct {
	lib, name string
	pos       token.Position
}

// call calls the function with args through the runtime and reports a
// failure with the position of engine.Func and what it was set for
// ("engine.Rooms: field OnEnter").
func (f *funcRef) call(rt *script.Runtime, what string, args ...goscript.Value) {
	if err := rt.CallFunc(f.lib, f.name, args...); err != nil {
		rt.Report(fmt.Errorf("%s: %s: %w", f.pos, what, err))
	}
}

// roomConfig is the Go side of engine.RoomConfig: the data fields of
// room.Config and the hooks as script functions.
type roomConfig struct {
	cfg              room.Config
	onEnter, onLeave *funcRef
	onLoad, onUnload *funcRef
}

var (
	funcRefType    *goscript.Type
	roomConfigType *goscript.Type
)

func init() {
	funcRefType = &goscript.Type{Name: "engine.FuncRef"}
	funcRefType.String = func(v goscript.Value) string {
		if f, ok := goscript.HostPointer[funcRef](funcRefType, v); ok {
			return "engine.Func(" + f.lib + ", " + f.name + ")"
		}
		return "engine.Func"
	}
	roomConfigType = newConfigType("engine.RoomConfig", map[string]field[roomConfig]{
		"Default":        stringField(func(c *roomConfig) *string { return &c.cfg.Default }),
		"Out":            float32Field(func(c *roomConfig) *float32 { return &c.cfg.Out }),
		"In":             float32Field(func(c *roomConfig) *float32 { return &c.cfg.In }),
		"Slide":          float32Field(func(c *roomConfig) *float32 { return &c.cfg.Slide }),
		"EffectEase":     float32Field(func(c *roomConfig) *float32 { return &c.cfg.EffectEase }),
		"KeepSimulating": boolField(func(c *roomConfig) *bool { return &c.cfg.KeepSimulating }),
		"OnEnter":        funcRefField(func(c *roomConfig) **funcRef { return &c.onEnter }),
		"OnLeave":        funcRefField(func(c *roomConfig) **funcRef { return &c.onLeave }),
		"OnLoad":         funcRefField(func(c *roomConfig) **funcRef { return &c.onLoad }),
		"OnUnload":       funcRefField(func(c *roomConfig) **funcRef { return &c.onUnload }),
	})
}

// funcRefField is a config field that takes engine.Func(lib, name).
func funcRefField[T any](ptr func(*T) **funcRef) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.HostValue(funcRefType, *ptr(p)) },
		set: func(p *T, v goscript.Value) error {
			if v.IsNil() {
				*ptr(p) = nil
				return nil
			}
			f, ok := goscript.HostPointer[funcRef](funcRefType, v)
			if !ok {
				return fmt.Errorf("want engine.Func(library, name), got %s", v.Kind())
			}
			*ptr(p) = f
			return nil
		},
	}
}

// funcCall is engine.Func(lib, name).
func funcCall(c *goscript.Call) error {
	lib, err := c.String(0)
	if err != nil {
		return err
	}
	name, err := c.String(1)
	if err != nil {
		return err
	}
	if lib == "" || name == "" {
		return errors.New("the library and the function name must not be empty")
	}
	if n, inLib := script.LibraryOf(lib + "/x" + script.Suffix); !inLib || n == "" {
		return fmt.Errorf("argument 1: %q is not a script library: a library is a folder <package>/%s/<name>", lib, script.LibraryDir)
	}
	c.Return(goscript.HostValue(funcRefType, &funcRef{lib: lib, name: name, pos: c.Pos()}))
	return nil
}

// roomsCall is engine.Rooms() and engine.Rooms(engine.RoomConfig{...}): the
// settings of the room director, which every game has.
func (d *describer) roomsCall(c *goscript.Call) error {
	if d.rooms {
		return errors.New("called twice")
	}
	rc, err := configArg[roomConfig](c, roomConfigType, 0)
	if err != nil {
		return err
	}
	d.rooms = true
	if rc.cfg.Default != "" && d.conflict(c, "engine.Rooms: field Default", "defaultTransition") {
		return nil
	}
	d.addRooms(*rc)
	return nil
}

// addRooms adds the step that installs the room director with rc and
// registers the transitions of game.json and of engine.Transition, also those
// called after engine.Rooms: the step runs once main has returned.
func (d *describer) addRooms(rc roomConfig) {
	g := d.g
	if name := d.config.DefaultTransition; name != nil {
		rc.cfg.Default = *name
	}
	g.steps = append(g.steps, func(e *game.Engine) {
		cfg := rc.install(e)
		cfg.OnError = g.onError
		r := room.Install(e, cfg)
		for _, t := range g.transitions {
			r.RegisterTimed(t.name, room.Shader(e, t.shader), t.out, t.in)
		}
	})
}

// transitionCall is engine.Transition(name, shader): a room transition drawn
// by a post shader (room.Shader), for exits, room.GoToWith and
// RoomConfig.Default to name.
func (d *describer) transitionCall(c *goscript.Call) error {
	name, err := c.String(0)
	if err != nil {
		return err
	}
	key, err := c.String(1)
	if err != nil {
		return err
	}
	switch {
	case name == "":
		return errors.New("argument 1: the transition needs a name")
	case slices.Contains(gameconfig.BuiltinTransitions, name):
		return fmt.Errorf("argument 1: %q is built in", name)
	case !strings.HasSuffix(key, ".kage"):
		return fmt.Errorf("argument 2: %q is not a shader: want a .kage asset key", key)
	}
	if at := d.config.TransitionPos(name); at != "" {
		d.conflicts = append(d.conflicts, fmt.Errorf("%s: engine.Transition: %s defines the transition %q too; keep one of them", c.Pos(), at, name))
		return nil
	}
	if d.hasTransition(name) {
		return fmt.Errorf("argument 1: transition %q is already defined", name)
	}
	d.g.transitions = append(d.g.transitions, transitionDesc{name: name, shader: key, out: -1, in: -1})
	return nil
}

// addTransitions adds the transitions of game.json.
func (g *Game) addTransitions(list []gameconfig.Transition) {
	for _, t := range list {
		desc := transitionDesc{name: t.Name, shader: t.Shader, out: -1, in: -1}
		assign(&desc.out, t.Out)
		assign(&desc.in, t.In)
		g.transitions = append(g.transitions, desc)
	}
}

// hasTransition reports whether the game defines the transition name.
func (d *describer) hasTransition(name string) bool {
	return slices.ContainsFunc(d.g.transitions, func(t transitionDesc) bool { return t.name == name })
}

// checkDefaultTransition checks "defaultTransition" of game.json once main
// has returned, which may define the transition it names.
func (d *describer) checkDefaultTransition() error {
	name := d.config.DefaultTransition
	if name == nil || slices.Contains(gameconfig.BuiltinTransitions, *name) || d.hasTransition(*name) {
		return nil
	}
	return fmt.Errorf("%s: defaultTransition: the game has no transition %q", d.config.Pos("defaultTransition"), *name)
}

// install returns the room.Config of the engine e, with the hooks calling
// their script functions on e's script runtime. Hooks run when the director
// loads, enters, leaves or unloads a room (see room.Config), as script
// calls that may use every host call, room.* included.
func (rc roomConfig) install(e *game.Engine) room.Config {
	cfg := rc.cfg
	rt := script.Of(e.World())
	if f := rc.onEnter; f != nil {
		cfg.OnEnter = func(ev room.Entered) {
			f.call(rt, "engine.Rooms: field OnEnter", goscript.String(ev.From), goscript.String(ev.To), goscript.String(ev.Spawn))
		}
	}
	if f := rc.onLeave; f != nil {
		cfg.OnLeave = func(ev room.Left) {
			f.call(rt, "engine.Rooms: field OnLeave", goscript.String(ev.From), goscript.String(ev.To))
		}
	}
	if f := rc.onLoad; f != nil {
		cfg.OnLoad = func(r *game.Room) { f.call(rt, "engine.Rooms: field OnLoad", goscript.String(r.ID())) }
	}
	if f := rc.onUnload; f != nil {
		cfg.OnUnload = func(r *game.Room) { f.call(rt, "engine.Rooms: field OnUnload", goscript.String(r.ID())) }
	}
	return cfg
}
