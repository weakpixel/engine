package scriptgame

import (
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// settingKeys are the functions of the engine namespace that make a setting
// game.json can hold, with its key there. An object stands for all it holds:
// a window has one size and a game one start, wherever they are set.
var settingKeys = map[string]string{
	"Title":        "title",
	"Window":       "window",
	"Resolution":   "screen.width",
	"IntegerScale": "screen.integerScale",
	"Zoom":         "screen.zoom",
	"Background":   "screen.background",
	"TPS":          "tps",
	"Startup":      "startupScreen",
	"Bindings":     "input.bindings",
	"Mapping":      "input.mappings",
	"Players":      "input.players",
	"StartWorld":   "start",
	"Behaviors":    "scripts.objects",
}

// readConfig parses the game.json of src and puts its settings into the
// description, before main adds the rest.
func (d *describer) readConfig(src Source) error {
	if src.Config == nil {
		return nil
	}
	c, err := gameconfig.Parse(src.ConfigName, src.Config)
	if err != nil {
		return err
	}
	d.config = c
	g := d.g
	assign(&g.title, c.Title)
	if s := c.Window; s != nil {
		g.winW, g.winH = s.Width, s.Height
	}
	if s := c.Screen.Size; s != nil {
		g.width, g.height = s.Width, s.Height
	}
	assign(&g.integerScale, c.Screen.IntegerScale)
	if z := c.Screen.Zoom; z != nil {
		g.zoom = float32(*z)
	}
	if b := c.Screen.Background; b != nil {
		g.background, g.hasBackground = gfx.RGBA(b.R, b.G, b.B, b.A), true
	}
	assign(&g.tps, c.TPS)
	assign(&g.startup, c.StartupScreen)
	assign(&g.bindings, c.Input.Bindings)
	assign(&g.players, c.Input.Players)
	g.mappings = append(g.mappings, c.Input.Mappings...)
	if s := c.Start; s != nil {
		g.first = Start(*s)
	}
	g.addTransitions(c.Transitions)
	d.addPost(c.Post)
	for _, l := range c.ScreenLayers {
		g.screenLayers = append(g.screenLayers, worldmap.ScreenLayer(l))
	}
	if len(c.CollisionLayers) > 0 {
		g.collisionLayers = make(map[collision.Layers]string, len(c.CollisionLayers))
	}
	for _, l := range c.CollisionLayers {
		g.collisionLayers[collision.Layer(*l.Layer)] = l.Name
	}
	return nil
}

// assign sets dst to a setting the file has.
func assign[T any](dst, value *T) {
	if value != nil {
		*dst = *value
	}
}

// setting wraps the function name of the engine namespace: a call that makes
// a setting game.json has too is kept as a conflict and does nothing else.
func (d *describer) setting(name string, fn func(*goscript.Call) error) func(*goscript.Call) error {
	key, ok := settingKeys[name]
	if !ok {
		return fn
	}
	return func(c *goscript.Call) error {
		if d.conflict(c, "engine."+name, key) {
			return nil
		}
		return fn(c)
	}
}

// conflict reports whether game.json sets key, which the call of function
// name sets too. Every conflict is kept, so that all show at once: a setting
// has one home, and none of the two wins.
func (d *describer) conflict(c *goscript.Call, name, key string) bool {
	if !d.config.Has(key) {
		return false
	}
	d.conflicts = append(d.conflicts, fmt.Errorf("%s: %s: %s sets %q too; keep one of them", c.Pos(), name, d.config.Pos(key), key))
	return true
}

// behaviorStage is the stage of the root's behaviors runner that the
// "scripts.objects" setting names, and false for gameconfig.ObjectScriptsNone.
// A name that is none of gameconfig.ObjectScriptStages is not possible after
// Parse.
func behaviorStage(name string) (stage game.Stage, run bool) {
	if name == gameconfig.ObjectScriptsNone {
		return 0, false
	}
	for st := game.StageInput; st <= game.StagePost; st++ {
		if st.String() == name {
			return st, true
		}
	}
	panic("scriptgame: unknown behaviors stage " + name)
}
