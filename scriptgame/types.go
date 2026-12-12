package scriptgame

import (
	"fmt"

	"github.com/weakpixel/engine/collision"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/physics"
	"github.com/weakpixel/engine/xmath"
)

// The host types of the engine namespace. Host types are process-wide in
// goscript, so these are package variables shared by every setup
// environment.
var (
	sceneOptionsType    *goscript.Type
	collisionConfigType *goscript.Type
	materialType        *goscript.Type
	physicsConfigType   *goscript.Type
	sceneType           *goscript.Type
)

func init() {
	sceneOptionsType = newConfigType("engine.SceneOptions", map[string]field[game.SceneOptions]{
		"UpdateBelow": boolField(func(o *game.SceneOptions) *bool { return &o.UpdateBelow }),
		"InputBelow":  boolField(func(o *game.SceneOptions) *bool { return &o.InputBelow }),
		"DrawBelow":   boolField(func(o *game.SceneOptions) *bool { return &o.DrawBelow }),
		"PauseTime":   boolField(func(o *game.SceneOptions) *bool { return &o.PauseTime }),
		"Layer": {
			get: func(o *game.SceneOptions) goscript.Value { return goscript.Int(int64(o.Layer)) },
			set: func(o *game.SceneOptions, v goscript.Value) error {
				n, ok := v.AsInt()
				if !ok || n < -32768 || n > 32767 {
					return fmt.Errorf("want an int from -32768 to 32767, got %s", v)
				}
				o.Layer = int16(n)
				return nil
			},
		},
	})
	collisionConfigType = newConfigType("engine.CollisionConfig", map[string]field[collision.Config]{
		"CellSize": float32Field(func(c *collision.Config) *float32 { return &c.CellSize }),
		"Stay":     boolField(func(c *collision.Config) *bool { return &c.Stay }),
	})
	materialType = newConfigType("engine.Material", map[string]field[physics.Material]{
		"Bounce":     float32Field(func(m *physics.Material) *float32 { return &m.Bounce }),
		"Friction":   float32Field(func(m *physics.Material) *float32 { return &m.Friction }),
		"SurfaceVel": vec2Field(func(m *physics.Material) *xmath.Vec2 { return &m.SurfaceVel }),
	})
	physicsConfigType = newConfigType("engine.PhysicsConfig", map[string]field[physics.Config]{
		"Gravity":    vec2Field(func(c *physics.Config) *xmath.Vec2 { return &c.Gravity }),
		"Substeps":   intField(func(c *physics.Config) *int { return &c.Substeps }),
		"Iterations": intField(func(c *physics.Config) *int { return &c.Iterations }),
		"DefaultMaterial": {
			get: func(c *physics.Config) goscript.Value {
				m := c.DefaultMaterial
				if m == nil {
					m = new(physics.Material)
				}
				return goscript.HostValue(materialType, m)
			},
			set: func(c *physics.Config, v goscript.Value) error {
				m, ok := goscript.HostPointer[physics.Material](materialType, v)
				if !ok {
					return fmt.Errorf("want an %s, got %s", materialType.Name, v.Kind())
				}
				cp := *m
				c.DefaultMaterial = &cp
				return nil
			},
		},
		"Collision": {
			get: func(c *physics.Config) goscript.Value {
				cc := c.Collision
				return goscript.HostValue(collisionConfigType, &cc)
			},
			set: func(c *physics.Config, v goscript.Value) error {
				cc, ok := goscript.HostPointer[collision.Config](collisionConfigType, v)
				if !ok {
					return fmt.Errorf("want an %s, got %s", collisionConfigType.Name, v.Kind())
				}
				c.Collision = *cc
				return nil
			},
		},
	})
	// The scene a script describes: its methods add systems to it.
	sceneType = &goscript.Type{
		Name: "engine.SceneRef",
		Methods: map[string]func(*goscript.Call) error{
			"System":    sceneSystem,
			"Behaviors": sceneBehaviors,
		},
	}
}
