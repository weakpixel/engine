package scriptgame

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/xmath"
)

// describer collects what main describes while it runs: the host functions
// of the engine namespace write into its Game.
type describer struct {
	g *Game
	// direct is what engine.DirectRun returns.
	direct bool
	// config is the parsed game.json, empty without one; conflicts are the
	// calls that make a setting it has too.
	config    *gameconfig.Config
	conflicts []error
	// physics, collision, rooms, speech and behaviors are set once the call
	// was made, for the "twice" and "both" errors; without the call, finish
	// adds the rooms and the root's behaviors runner with their defaults.
	physics, collision, rooms, speech, behaviors bool
	// camera and final are set once CameraRig and FinalPass were called.
	camera, final bool
	// groups are the layer groups described so far, in the order of their
	// ids; targets counts the post targets (PostTarget, three per Bloom),
	// so a pass can be checked against what exists before it.
	groups      []render.GroupOptions
	targets     int
	actionNames map[string]bool
	sceneNames  map[string]bool
}

func newDescriber(src Source) *describer {
	return &describer{g: &Game{startup: true, chosen: src.Start, tests: src.Tests || library.TestFile(src.Start.World)}, config: &gameconfig.Config{}, direct: src.direct(), actionNames: map[string]bool{}, sceneNames: map[string]bool{}}
}

// env returns the environment game.gs compiles against: the value
// constructors and the engine namespace, nothing else.
func (d *describer) env() *goscript.Env {
	env := goscript.NewEnv()
	env.Type(script.Vec2Type)
	env.Type(script.ColorType)
	env.Func("vec2", func(c *goscript.Call) error {
		x, err := c.Float(0)
		if err != nil {
			return err
		}
		y, err := c.Float(1)
		if err != nil {
			return err
		}
		c.Return(script.Vec2Value(xmath.V(float32(x), float32(y))))
		return nil
	})
	env.Func("rgba", func(c *goscript.Call) error { return colorCall(c, 4) })
	env.Func("rgb", func(c *goscript.Call) error { return colorCall(c, 3) })
	env.Func("rect", rectCall)
	for _, t := range []*goscript.Type{
		sceneOptionsType, collisionConfigType, materialType, physicsConfigType,
		roomConfigType, speechConfigType, groupConfigType, passType, bloomConfigType,
		cameraConfigType, shakeConfigType, rectType,
	} {
		env.Type(t)
	}
	env.FieldType(sceneType)
	env.FieldType(funcRefType)
	for _, globals := range []map[string]goscript.Value{renderGlobals(), audioCameraGlobals()} {
		for name, v := range globals {
			env.Global("engine."+name, v)
		}
	}
	for name, stage := range map[string]game.Stage{"Input": game.StageInput, "Simulate": game.StageSimulate, "Camera": game.StageCamera, "Post": game.StagePost} {
		env.Global("engine."+name, goscript.Int(int64(stage)))
	}
	for name, fn := range d.functions() {
		env.Func("engine."+name, named("engine."+name, d.setting(name, fn)))
	}
	// The ebiten namespace: the constants and the window setters, which main
	// records; the calls that need a running game fail with a message that
	// says so.
	script.AddEbitenSetup(env, d.windowOp)
	for _, name := range script.EbitenRuntimeFuncs() {
		env.Func("ebiten."+name, func(*goscript.Call) error {
			return fmt.Errorf("ebiten.%s: not available in main: the game is not running yet; call it from a script", name)
		})
	}
	return env
}

// windowOp records a window setter main called. The title and the size are
// the settings engine.Title and engine.Window write, so the later call of
// either wins; every other setter keeps its last call, per kind.
func (d *describer) windowOp(c *goscript.Call, op script.WindowOp) error {
	g := d.g
	switch op.Kind {
	case script.WindowTitle:
		if d.conflict(c, "ebiten.SetWindowTitle", "title") {
			return nil
		}
		g.title = op.S
	case script.WindowSize:
		if d.conflict(c, "ebiten.SetWindowSize", "window") {
			return nil
		}
		g.winW, g.winH = op.N[0], op.N[1]
	default:
		for i := range g.window {
			if g.window[i].Kind == op.Kind {
				g.window[i] = op
				return nil
			}
		}
		g.window = append(g.window, op)
	}
	return nil
}

// named makes errors of fn start with the function's name: a host error
// carries the position of the call but not what was called.
func named(name string, fn func(*goscript.Call) error) func(*goscript.Call) error {
	return func(c *goscript.Call) error {
		if err := fn(c); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
}

// colorCall makes a color from n integer channels (alpha 255 for rgb).
func colorCall(c *goscript.Call, n int) error {
	ch := [4]uint8{0, 0, 0, 255}
	for i := range n {
		v, err := c.Int(i)
		if err != nil {
			return err
		}
		if v < 0 || v > 255 {
			return fmt.Errorf("argument %d: channel %d is not in 0..255", i+1, v)
		}
		ch[i] = uint8(v)
	}
	c.Return(script.ColorValue(gfx.RGBA(ch[0], ch[1], ch[2], ch[3])))
	return nil
}

// functions returns the functions of the engine namespace by name.
func (d *describer) functions() map[string]func(*goscript.Call) error {
	g := d.g
	return map[string]func(*goscript.Call) error{
		"Title": func(c *goscript.Call) (err error) { g.title, err = c.String(0); return },
		"Window": func(c *goscript.Call) error {
			w, h, err := twoInts(c)
			g.winW, g.winH = w, h
			return err
		},
		"Resolution": func(c *goscript.Call) error {
			w, h, err := twoInts(c)
			g.width, g.height = w, h
			return err
		},
		"IntegerScale": func(c *goscript.Call) (err error) { g.integerScale, err = c.Bool(0); return },
		"PixelSnap": func(c *goscript.Call) error {
			when, err := c.String(0)
			if err != nil {
				return err
			}
			g.pixelSnap = when
			return gameconfig.CheckPixelSnap(when)
		},
		"TPS": func(c *goscript.Call) error {
			n, err := c.Int(0)
			g.tps = int(n)
			return err
		},
		"Zoom": func(c *goscript.Call) error {
			z, err := c.Float(0)
			g.zoom = float32(z)
			return err
		},
		"Background": func(c *goscript.Call) error {
			col, ok := script.AsColor(c.Arg(0))
			if !ok {
				return fmt.Errorf("argument 1: want a Color (rgb or rgba), got %s", c.Arg(0).Kind())
			}
			g.background, g.hasBackground = col, true
			return nil
		},
		"Startup": func(c *goscript.Call) (err error) { g.startup, err = c.Bool(0); return },
		"DirectRun": func(c *goscript.Call) error {
			d.g.asksDirect = true
			c.Return(goscript.Bool(d.direct))
			return nil
		},
		"ButtonAction": func(c *goscript.Call) error { return d.action(c, input.Button) },
		"AxisAction":   func(c *goscript.Call) error { return d.action(c, input.Axis) },
		"Vec2Action":   func(c *goscript.Call) error { return d.action(c, input.Vec2) },
		"Bindings":     func(c *goscript.Call) (err error) { g.bindings, err = c.String(0); return },
		"Mapping": func(c *goscript.Call) error {
			name, err := c.String(0)
			if err != nil {
				return err
			}
			// The mapping goes on every player's stack when the engine is
			// set up (Setup), the way a Go game pushes it in its start hook.
			g.mappings = append(g.mappings, name)
			return nil
		},
		"Players": func(c *goscript.Call) error {
			n, err := c.Int(0)
			g.players = int(n)
			return err
		},
		"Physics":    d.physicsCall,
		"Collision":  d.collisionCall,
		"Rooms":      d.roomsCall,
		"Transition": d.transitionCall,
		"Func":       funcCall,
		"Speech":     d.speechCall,
		"YSort":      d.ySortCall,
		"Group":      d.groupCall,
		"PostPass":   d.postPassCall,
		"FinalPass":  d.finalPassCall,
		"PostTarget": d.postTargetCall,
		"Bloom":      d.bloomCall,
		"PostFade":   d.postFadeCall,
		"CameraRig":  d.cameraRigCall,
		"Volume":     d.volumeCall,
		"Master":     d.masterCall,
		"TimeScale":  d.timeScaleCall,
		"System": func(c *goscript.Call) error {
			stage, name, lib, typ, err := systemArgs(c, 0)
			if err != nil {
				return err
			}
			g.steps = append(g.steps, func(e *game.Engine) { e.AddRunner(stage, name, script.System(lib, typ)) })
			return nil
		},
		"Behaviors": func(c *goscript.Call) error {
			if d.behaviors {
				return errors.New("called twice: the root has one behaviors runner")
			}
			stage, err := stageArg(c, 0)
			if err != nil {
				return err
			}
			d.behaviors = true
			g.steps = append(g.steps, func(e *game.Engine) { e.AddRunner(stage, "behaviors", script.Behaviors()) })
			return nil
		},
		"Scene": d.sceneCall,
		"StartWorld": func(c *goscript.Call) error {
			if g.first.World != "" {
				return errors.New("called twice: a game has one first room")
			}
			var fr Start
			var err error
			if fr.World, err = c.String(0); err != nil {
				return err
			}
			if !fileformat.HasSuffix(fr.World, worldfile.Suffix) {
				return fmt.Errorf("argument 1: %q is not a %s world", fr.World, worldfile.Suffix)
			}
			if fr.Room, err = c.String(1); err != nil {
				return err
			}
			if fr.Spawn, err = c.String(2); err != nil {
				return err
			}
			g.first = fr
			return nil
		},
	}
}

// twoInts returns the first two arguments of c as positive ints.
func twoInts(c *goscript.Call) (w, h int, err error) {
	a, err := c.Int(0)
	if err != nil {
		return 0, 0, err
	}
	b, err := c.Int(1)
	if err != nil {
		return 0, 0, err
	}
	if a <= 0 || b <= 0 {
		return 0, 0, fmt.Errorf("the size %dx%d is not positive", a, b)
	}
	return int(a), int(b), nil
}

// action declares an input action of kind k.
func (d *describer) action(c *goscript.Call, k input.Kind) error {
	name, err := c.String(0)
	if err != nil {
		return err
	}
	doc, err := c.String(1)
	if err != nil {
		return err
	}
	if name == "" {
		return errors.New("argument 1: the action name is empty")
	}
	if d.actionNames[name] {
		return fmt.Errorf("action %q is declared twice", name)
	}
	d.actionNames[name] = true
	d.g.actions = append(d.g.actions, action{name: name, doc: doc, kind: k})
	return nil
}

// physicsCall adds the physics system, which brings collision.
func (d *describer) physicsCall(c *goscript.Call) error {
	if d.physics || d.collision {
		return errors.New("a game has one physics or collision system: call Physics or Collision once")
	}
	cfg, err := configArg[physics.Config](c, physicsConfigType, 0)
	if err != nil {
		return err
	}
	d.physics = true
	conf := *cfg
	d.g.steps = append(d.g.steps, func(e *game.Engine) {
		e.AddRunner(game.StageSimulate, "physics", game.Wrap(physics.NewSystem(e.World(), conf)))
	})
	return nil
}

// collisionCall adds the collision system alone.
func (d *describer) collisionCall(c *goscript.Call) error {
	if d.physics || d.collision {
		return errors.New("a game has one physics or collision system: call Physics or Collision once")
	}
	cfg, err := configArg[collision.Config](c, collisionConfigType, 0)
	if err != nil {
		return err
	}
	d.collision = true
	conf := *cfg
	d.g.steps = append(d.g.steps, func(e *game.Engine) {
		e.AddRunner(game.StageSimulate, "collision", game.Wrap(collision.NewSystem(e.World(), conf)))
	})
	return nil
}

// stageArg returns argument i of c as a stage.
func stageArg(c *goscript.Call, i int) (game.Stage, error) {
	n, ok := c.Arg(i).AsInt()
	if !ok || n < int64(game.StageInput) || n > int64(game.StagePost) {
		return 0, fmt.Errorf("argument %d: want a stage (engine.Input, Simulate, Camera or Post), got %s", i+1, c.Arg(i))
	}
	return game.Stage(n), nil
}

// systemArgs reads (stage, name, library, type) from argument first on.
func systemArgs(c *goscript.Call, first int) (stage game.Stage, name, lib, typ string, err error) {
	if stage, err = stageArg(c, first); err != nil {
		return
	}
	if name, err = c.String(first + 1); err != nil {
		return
	}
	if lib, err = c.String(first + 2); err != nil {
		return
	}
	typ, err = c.String(first + 3)
	return
}

// sceneCall describes a scene and returns the value that adds systems to it.
func (d *describer) sceneCall(c *goscript.Call) error {
	name, err := c.String(0)
	if err != nil {
		return err
	}
	if name == "" {
		return errors.New("argument 1: the scene name is empty")
	}
	if d.sceneNames[name] {
		return fmt.Errorf("scene %q is declared twice", name)
	}
	opts, err := configArg[game.SceneOptions](c, sceneOptionsType, 1)
	if err != nil {
		return err
	}
	d.sceneNames[name] = true
	s := &sceneDesc{name: name, opts: *opts}
	d.g.scenes = append(d.g.scenes, s)
	c.Return(goscript.HostValue(sceneType, s))
	return nil
}

// sceneOf returns the scene the receiver of a scene method is.
func sceneOf(c *goscript.Call) (*sceneDesc, error) {
	s, ok := goscript.HostPointer[sceneDesc](sceneType, c.Arg(0))
	if !ok {
		return nil, errors.New("not a scene")
	}
	return s, nil
}

// sceneSystem is scene.System(stage, name, library, type).
func sceneSystem(c *goscript.Call) error {
	s, err := sceneOf(c)
	if err != nil {
		return err
	}
	stage, name, lib, typ, err := systemArgs(c, 1)
	if err != nil {
		return err
	}
	s.steps = append(s.steps, func(sc *game.Scene) { sc.AddRunner(stage, name, script.System(lib, typ)) })
	return nil
}

// sceneBehaviors is scene.Behaviors(stage).
func sceneBehaviors(c *goscript.Call) error {
	s, err := sceneOf(c)
	if err != nil {
		return err
	}
	stage, err := stageArg(c, 1)
	if err != nil {
		return err
	}
	s.steps = append(s.steps, func(sc *game.Scene) { sc.AddRunner(stage, "behaviors", script.Behaviors()) })
	return nil
}
