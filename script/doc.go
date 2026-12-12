// Package script runs goscript scripts inside a game.Engine.
//
// [Install] wires the runtime into an Engine: it builds the script
// environment from the registered Game Object components, registers the
// script asset kind (*.gs files, compiled on an asset worker and hot
// reloaded) and returns the [Runtime]. [System] then makes a struct type of
// a script library a game.Runner:
//
//	rt := script.Install(e, script.Config{})
//	e.AddRunner(game.StageSimulate, "movement", script.System("global/lib/moves", "Movement"))
//
// The type defines Init() (run once, when the system is set up and after
// every reload) and Update(dt) (run every tick with ctx.Time.Dt):
//
//	func (m *Movement) Update(dt) {
//		for e := range world.Query(comp.Transform, comp.game.Velocity) {
//			e.Transform.Pos += e.game.Velocity.V * dt
//		}
//	}
//
// Scripts reach components as e.Name (e.group.Name for a component with a
// group), name component types as comp.Name (under one root, so a component
// group cannot clash with an API namespace), and read resources as res.Name:
// read-only, with writable fields. They change the world through
// world.Spawn, world.Despawn and world.Remove, which queue like
// ctx.Commands. Reading and writing component fields,
// vector math and query loops allocate nothing.
//
// The guide is doc/guide/engine/scripting.md; the language is
// doc/design/goscript.md.
package script

//go:generate go run github.com/weakpixel/engine/tools/wpix gen
