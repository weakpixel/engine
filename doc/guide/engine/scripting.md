# Scripting

Package `script` runs [goscript](../../design/goscript.md) files inside a `game.Engine`. goscript is a small, dynamically typed language with Go syntax: a script is valid Go without a package clause and without imports, and types are optional annotations. Scripts read and write the same components and resources as Go systems, and the common paths allocate nothing.

Scripting is opt-in: `game` never imports `script`.

## Running a script system

```go
e := game.New(cfg)
script.Install(e, script.Config{})
e.AddRunner(game.StageSimulate, script.System("systems/movement.gs"))
```

`script.Install` builds the script environment from every Game Object component registered at that point and every resource type registered with `script.RegisterResource`, so call it after the game's packages are imported, like the other `Install` functions. It registers the script asset type and the library kind `script` (`*.gs`).

`script.System(key)` returns a `game.Runner` (and `game.Initializer`) for one file. A system script defines two optional functions:

```go
// systems/movement.gs
var speed = 60.0

func Init() {
	world.Spawn(gfx.Transform{Pos: vec2(10, 20)}, game.Velocity{V: vec2(1, 0)})
}

func Update(dt) {
	for e := range world.Query(gfx.Transform, game.Velocity) {
		e.gfx.Transform.Pos += e.game.Velocity.V * dt * speed
	}
}
```

- `Init()` runs once when the system is set up (for the root before the first tick, for a scene when it is first pushed), after the file's top-level vars and `init` functions.
- `Update(dt)` runs every tick of the system's stage with `ctx.Time.Dt` in seconds.

The system follows the run controls like any game system: scene covering, `Hold`, the editor's edit mode, time scale.

**Hot reload.** The file is an asset, compiled on an asset worker. When it changes (`Config.WatchInterval` or `Config.AssetChanges`), the next tick loads the new version: top-level vars start fresh and `Init()` runs again. A version that fails to compile is reported to `game.Config.OnAssetError` with `file:line:col` and the old version keeps running.

**Errors.** A runtime error in `Init` or `Update` goes to `script.Config.OnError` (default: the `log` package) with the script position and call trace; the system runs again next tick. `script.Config.Budget` bounds the loop iterations and calls of one call (default `script.DefaultBudget`, about a million), so a runaway loop stops with an error instead of freezing the game.

## Values

| Script | Go | Notes |
| --- | --- | --- |
| `int`, `float`, `bool`, `string` | `int64`, `float64`, `bool`, `string` | Component fields of any int or float size read and write as these. |
| `Vec2`, `vec2(x, y)`, `Vec2{X: x, Y: y}` | `xmath.Vec2` | `+` and `-` between vectors, `*` and `/` by a number, unary `-`, fields `X`, `Y`, methods `Len()`, `Norm()`, `Dot(v)`, `Angle()`. |
| `Color`, `rgba(r, g, b, a)` | `gfx.Color` | Channels 0..255 as fields `R`, `G`, `B`, `A`; prints as `#rrggbbaa`. |
| `Entity` | `ecs.Entity` | Compares with `==`; the zero entity reads as `nil`. |
| `list{...}`, `dict{...}`, script structs, closures | | The language's own values: [goscript.md](../../design/goscript.md#the-language). |

`Vec2`, `Color` and `Entity` live inside the script value itself, so making them and computing with them never allocates.

## Components

An entity has no methods. Its components are `e.group.Name`, the component's GOD key `group:Name` written as a selector:

```go
t := e.gfx.Transform     // a reference into the World: nil when absent
t.Pos.X += 1             // writes the component in place
if e.game.Key != nil { ... }
e.game.Weapon = game.Weapon{Ammo: 30} // adds or replaces, queued
world.Remove(e, game.Frozen)          // removes, queued
```

- Reading `e.group.Name` returns a reference to the component in ECS memory. Reading and writing its fields is direct: no copy, no allocation. Nested structs are references too (`e.game.Hitbox.Box.Min.X = 2`).
- Assigning a value (`e.g.N = g.N{...}` or another entity's component) copies it now and queues `SetComp` on the stage's commands, like `ctx.Commands`: the change applies after the stage. Assigning `nil` is an error: use `world.Remove`.
- Component groups (`gfx`, `game`, `physics`, ...) are reserved names: a script variable, parameter or struct field named like a group is a compile error, so `x.gfx.Transform` always means a component. A component name that does not exist is a compile error.
- References are valid for the script call that read them. A reference kept in a top-level var and used in a later tick fails with `stale reference to <type>`, because the ECS may have moved the row; keep the entity instead.
- Field types scripts reach: bool, ints, uints, floats, string, `Vec2`, `Color`, `Entity` and nested structs. Other fields (slices, maps, pointers, asset handles) fail with `field T.F (<type>) is not reachable from scripts`.

A component literal `g.N{A: 1}` names its fields; omitted fields are zero. It allocates (a literal makes a value).

## Resources

`world.group.Name` is the ECS resource registered with `script.RegisterResource[T](group, name)` before `Install`:

```go
// Go, before script.Install:
script.RegisterResource[Settings]("game", "Settings")
```

```go
// script:
if s := world.game.Settings; s != nil {
	s.Level++                 // writes the resource
}
world.game.Settings = game.Settings{Level: 1} // replaces it now (ecs.SetResource)
```

A missing resource reads as `nil`. References to resources follow the same one-call rule as components.

## World

| Call | Effect |
| --- | --- |
| `world.Spawn(values...)` | Queues a new entity with the given components (literals or references, copied now) and makes the system's scene own it, like `ctx.Spawn`. Returns nothing. |
| `world.Despawn(e)` | Queues deleting `e`; a dead entity is ignored when the commands apply. |
| `world.Remove(e, types...)` | Queues removing components: `world.Remove(e, game.Frozen, gfx.Sprite)`. |
| `world.Alive(e)` | Reports whether `e` is live; `nil` is not. |
| `world.Query(types...)` | A query over the entities that have every listed component. |

## Queries

```go
for e := range world.Query(gfx.Transform, game.Enemy).Without(game.Frozen) {
	e.gfx.Transform.Pos.Y += 1
}
```

- The loop yields the entity; read its components with `e.group.Name`.
- `.With(types...)` adds required components, `.Without(types...)` excludes components. At most 8 of each.
- A query is built once per runtime and cached by its component sets, so writing `world.Query(...)` inline in `Update` costs a map lookup and nothing else after the first tick. The order of the types does not matter.
- Structural changes inside the loop (`Spawn`, `Despawn`, adding or removing components) are queued, so the loop never sees them.
- Loops nest freely, also over the same query.

## Costs

| Never allocates | Allocates (by design) |
| --- | --- |
| Calling `Update`, query loops, component and resource field reads and writes | Component literals, `world.Spawn`, assigning a component, `world.Remove`, `world.Despawn` (queued commands) |
| `Vec2`, `Color` and `Entity` values and math | String concatenation, lists, dicts, closures, script structs |
| `world.Query(...)` after its first call | The first call of each distinct query |

`script/alloc_test.go` checks the left column at 0 allocs/op. `BenchmarkMove1000` (a query over 1000 entities, two component reads, a vector multiply-add and a write each) runs at about 0.17 ms per tick against 0.007 ms for the same `ecs.View2` loop in Go.

## Adding your own functions

`script.Config.Env` receives the script environment (`*goscript.Env`) before any script compiles:

```go
script.Install(e, script.Config{Env: func(env *goscript.Env) {
	env.Func("score.Add", func(c *goscript.Call) error {
		n, err := c.Int(0)
		if err != nil {
			return err
		}
		addScore(n)
		return nil
	})
}})
```

A host function gets its arguments in place and returns results with `c.Return`, without allocating. The host API (functions, host types with fields, methods and operators) is documented in the package doc of `goscript`.

## Panics

| Message | Cause |
| --- | --- |
| `script: Install called twice for this Engine` | A second `Install` on the same Engine. |
| `script: Install was not called for this Engine` | A `script.System` added to an Engine without a runtime, when the system is set up. |
| `script: resource group and name must be identifiers` | `RegisterResource` with an empty or invalid group or name. |
| `script: resource type must be a struct` | `RegisterResource` with a non-struct `T`. |
| `script: resource <group:name> registered twice with different types` | Two `RegisterResource` calls for the same key with different types. |

## Not built yet

Behaviors (one script per entity, attached in the level editor, with editor parameters and a data bag), the engine API in scripts (input, sound, tween, camera, ...), asset handles, `prefab.Spawn`, scene scripts and the tooling (`wpix script check`, editor support) come in later milestones: [goscript.md](../../design/goscript.md#not-built-yet).
