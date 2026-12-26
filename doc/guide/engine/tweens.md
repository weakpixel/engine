# Tweens

Package `tween` animates component fields over time: "move this enemy to (120, 40) with a little overshoot", "pulse this coin forever", "fade this sprite out, then delete it". One call starts a tween, the engine runs it, and an `ID` controls it.

Tweens are not components. A `tween.Tweens` resource owns every running tween, in one typed pool per field, so starting or ending a tween never moves an entity between archetypes and any number of tweens can run on one entity. They are runtime behavior started by code; worlds, prefabs and the editor's inspector do not see them.

- [Starting a tween](#starting-a-tween)
- [Options](#options)
- [Easing](#easing)
- [Sequences](#sequences)
- [Control](#control)
- [Overwrite and Additive](#overwrite-and-additive)
- [Your own fields](#your-own-fields)
- [Fields by path](#fields-by-path)
- [Tween motion](#tween-motion)
- [Callbacks and their cost](#callbacks-and-their-cost)
- [Dead targets](#dead-targets)
- [Pause and the editor](#pause-and-the-editor)
- [Performance](#performance)
- [Panics](#panics)

## Starting a tween

`game.Engine` creates the `Tweens`, publishes it as a World resource and returns it from `Engine.Tweens()`. A game system gets it as `ctx.Engine.Tweens()`; any other system gets it from the World (`ecs.GetResource[tween.Tweens](w)`):

```go
func hitSystem(ctx *game.Context) {
	tw := ctx.Engine.Tweens()
	tween.To(tw, enemy, tween.Pos, gfx.Vec2{X: 120, Y: 40}, 0.4).Ease(tween.OutBack)
}
```

`To(tw, e, lens, to, seconds)` tweens the field `lens` selects on entity `e` from its current value to `to`, over `seconds`. `From(tw, e, lens, from, seconds)` goes the other way: from `from` to the current value. Both read the current value when the tween actually starts, after its delay and after the previous tween of its sequence, so game code may move the entity until then. A zero or negative `seconds` jumps to the end value when the tween starts.

`To` and `From` are functions, not methods, because Go methods cannot have type parameters. The value type is checked at compile time: `tween.To(tw, e, tween.Pos, 3, 1)` does not compile, since `Pos` animates a `gfx.Vec2`.

The built-in lenses:

| Lens | Field | Value |
| --- | --- | --- |
| `tween.Pos` | `gfx.Transform.Pos` | `gfx.Vec2` |
| `tween.Scale` | `gfx.Transform.Scale` | `gfx.Vec2`; a zero `Scale` counts as (1, 1), as when drawing |
| `tween.Rot` | `gfx.Transform.Rot` | `float32`, radians |
| `tween.Tint` | `gfx.Sprite.Tint` | `gfx.Color`; the zero color counts as opaque white |
| `tween.Params` | `gfx.Sprite.Params` | `[4]float32` |
| `tween.Param(i)` | `gfx.Sprite.Params[i]` | `float32`, one shader parameter |

Fade a sprite out by tweening `Tint` to a color with zero alpha, such as `gfx.RGBA(255, 255, 255, 0)`. Drive a shader parameter with `Param(i)`; tweens on different parameters of one sprite do not overwrite each other.

## Options

`To` and `From` return a `tween.Builder`. Chain options on it; each writes straight into the tween, so their order does not matter.

| Option | Effect |
| --- | --- |
| `Ease(e)` | The easing curve ([Easing](#easing)); default `Linear` |
| `EaseFunc(f)` | A custom curve `func(t float32) float32`, used instead of `Ease` |
| `Delay(s)` | Wait `s` seconds before starting; negative counts as 0 |
| `Speed(f)` | Scale the tween's clock, delay included: 2 is twice as fast, 0 freezes it |
| `Unscaled()` | Run on real time: advance by the unscaled tick while the game's [time scale](engine.md#time) slows down or stops (a pause menu's own animations) |
| `Repeat(n)` | Run the cycle `n` more times; negative repeats forever |
| `Yoyo()` | Run every second cycle backwards, with the ease mirrored |
| `Relative()` | The `To` (or `From`) value is an offset from the start value |
| `Additive()` | Write the change per tick instead of the value ([Overwrite and Additive](#overwrite-and-additive)) |
| `DespawnOnDone()` | Delete the entity when the tween finishes |
| `OnDone(f)` | Call `f` when the tween finishes ([Callbacks](#callbacks-and-their-cost)) |
| `Then(next)` | Hold `next` until this tween finishes ([Sequences](#sequences)) |
| `ID()` | The tween's `tween.ID` |

`Relative` and `Additive` are read when the tween starts, so set them right after `To` or `From`. Both are meant for numeric values (`float32`, `gfx.Vec2`, `[4]float32`), not colors.

Some common shapes:

```go
// Hit pop: from 1.3 times the size back to normal.
tween.From(tw, e, tween.Scale, gfx.Vec2{X: 1.3, Y: 1.3}, 0.18).Ease(tween.OutQuad)

// Bob up and down by 3 pixels, forever.
tween.To(tw, coin, tween.Pos, gfx.Vec2{Y: -3}, 0.6).Relative().Repeat(-1).Yoyo().Ease(tween.InOutSine)

// Death fade, then delete.
tween.To(tw, e, tween.Tint, gfx.RGBA(255, 255, 255, 0), 0.5).DespawnOnDone()
```

With `Repeat(n)` and `Yoyo()`, the tween finishes on the start value when `n` is odd (there and back) and on the end value when it is even.

## Easing

`tween.Ease` is an enum. Every curve is exactly 0 at the start of a cycle and exactly 1 at its end. In curves start slowly, Out curves end slowly, InOut curves do both.

| Ease | Shape |
| --- | --- |
| `Linear` | Constant speed (the zero value) |
| `InQuad`, `OutQuad`, `InOutQuad` | Gentle acceleration (t²) |
| `InCubic`, `OutCubic`, `InOutCubic` | Stronger acceleration (t³) |
| `InSine`, `OutSine`, `InOutSine` | Softest; good for bobbing and pulsing |
| `InExpo`, `OutExpo`, `InOutExpo` | Very sharp |
| `InBack`, `OutBack`, `InOutBack` | Pulls back past the start, or overshoots the end, by about 10% |
| `InElastic`, `OutElastic` | Springs around the start or end |
| `InBounce`, `OutBounce` | Bounces like a dropped ball |
| `Step` | Stays at the start value, jumps to the end value at the end of the cycle |

`EaseFunc(f)` takes any curve: `f` gets the time fraction in (0, 1) and returns the progress. It should return 0 at 0 and 1 at 1; the last cycle writes the exact end value either way, so a curve that ends off target cannot leave the field off target.

## Sequences

Start tweens one after another with `Sequence`, which holds each tween after the first until the previous one finishes and returns the first ID:

```go
up := tween.To(tw, e, tween.Scale, gfx.Vec2{X: 1.3, Y: 1.3}, 0.1).ID()
back := tween.To(tw, e, tween.Scale, gfx.Vec2{X: 1, Y: 1}, 0.1).ID()
fade := tween.To(tw, e, tween.Tint, gfx.RGBA(255, 255, 255, 0), 0.4).DespawnOnDone().ID()
tween.Sequence(tw, up, back, fade)
```

`b.Then(next)` does the same for two tweens. For parallel tweens, just start several. A held tween reads its start value when it is released, in the tick after the previous one finished. Killing a tween in a sequence kills the ones after it; completing it releases the next.

## Control

Every call on a finished or killed `ID` is a no-op, so gameplay code never has to track whether a tween still runs. The zero `ID` is never valid.

| Method | Effect |
| --- | --- |
| `tw.Kill(id)` | Stop where it is, without the end value or `OnDone`; kills the rest of its sequence |
| `tw.Complete(id)` | Write the end value and finish now: `OnDone` runs, the next tween of the sequence is released, `DespawnOnDone` is queued. A tween that has not started reads its start value first. For a tween that repeats forever, the end value is the `To` value |
| `tw.Pause(id, on)` | Pause or resume; the tween keeps its place and its delay |
| `tw.Running(id)` | Whether the tween has neither finished nor been killed (delayed, paused and held tweens are running) |
| `tw.KillEntity(e)` | Kill every tween on `e` |
| `tween.KillLens(tw, e, lens)` | Kill every tween of `lens` on `e`, additive ones included |
| `tween.KillField(tw, e, lens)` | The same for a [field lens](#fields-by-path) |
| `tw.Builder(id)` | The `Builder` of a running tween, to set options after the call that started it |
| `tw.Clear()` | Drop every tween, without values or callbacks |
| `tw.Len()` | The number of running tweens |

## Overwrite and Additive

When a tween starts, it kills a running tween on the same entity and lens: a new "move to" never fights an old one. The check happens at the start, not when `To` is called, so a delayed tween does not cut the running one short.

`Additive()` opts out. An additive tween writes the change since its last tick instead of a value, so additive tweens on one field stack with each other and with game code that moves the field, such as a shake on top of a move or on top of physics:

```go
tween.To(tw, e, tween.Pos, gfx.Vec2{X: 64}, 1).Relative().Additive()                      // move 64 right
tween.To(tw, e, tween.Pos, gfx.Vec2{Y: 2}, 0.05).Relative().Additive().Repeat(9).Yoyo() // shake on top
```

Use `Relative()` with `Additive()` for a "move by". An additive `To` with an absolute target still aims at that target on every axis, so it pulls the other tweens' offsets back. A non-additive tween on the same field writes absolute values and wins while it runs.

## Your own fields

A lens is one line. Create it once, as a package-level variable:

```go
type Health struct {
	Current, Max int32
	Shown        float32 // what the HP bar draws
}

var hpBar = tween.NewLens(func(h *Health) *float32 { return &h.Shown }, tween.LerpFloat)

tween.To(tw, player, hpBar, 40, 0.3).Ease(tween.OutCubic) // ease the bar down to 40
```

`get` returns a pointer into the component it is given. `lerp(a, b, t)` returns the value `t` of the way from `a` to `b`: exactly `a` at 0 and `b` at 1, and it must extrapolate for `t` outside [0, 1], because the Back and Elastic eases overshoot and `Relative` and `Additive` compute through it. The package's `LerpFloat`, `LerpVec2`, `LerpFloat4` and `LerpColor` (per channel in 0..1 RGBA, clamped) do. Each lens is its own field for the overwrite rule, so create a lens once and reuse it.

## Fields by path

Code that learns the field at run time, such as a script or data loaded from a file, cannot write a typed lens. A `FieldLens` names the field by data instead: the component's ID and Go type, and a dotted path to a field inside it.

```go
type Door struct {
	Local struct{ Pos gfx.Vec2 }
}

doorPos, err := tween.NewFieldLens(ecs.RegisterComp[Door](), reflect.TypeFor[Door](), "Local.Pos", tween.LerpVec2)
if err != nil {
	return err
}
tween.ToField(tw, door, doorPos, gfx.Vec2{Y: -32}, 0.5).Relative()
```

`ToField` and `FromField` work like `To` and `From`, and every option and control function applies. Each step of the path names an exported, non-embedded field, and every step but the last is a struct (not a pointer), so the field lives inside the component. `NewFieldLens` returns an error for a path that does not resolve and for a field whose type is not the lens's value type.

`NewFieldLens` uses reflection once, to find the field's byte offset. Each tick then reads the component by ID (`ecs.World.GetCompOrNil`) and reaches the field at that offset with a pointer add, checking that the component has the type the path was resolved in. Like a typed lens, each `FieldLens` is its own field for the overwrite rule: create it once and reuse it. A typed lens and a field lens of the same field do not overwrite each other. Scripts share the engine's typed lenses for the fields that have one ([scripting](scripting.md#tweens)).

Prefer a typed lens in Go code: it is checked at compile time and costs a little less per tick ([Performance](#performance)).

## Tween motion

A `motion.Tween` component (GOD key `TweenMotion`) plays a tween that a world or prefab file describes, so a platform, a pulsing sprite or a door moves without code. The level editor's "Tween motion" feature writes it ([features](../god/features.md)), and `game.Engine` runs `motion.System` in the camera stage, right before the tween system.

| Field | Meaning |
|---|---|
| `Field` | The field to animate: a component key and a dotted path (`Sprite.Tint`, `Transform.Scale`, `Parent.Local.Pos`, `mylib.Health.Shown`). A float, `Vec2` or `Color` field. Empty means the position (below). |
| `Value` | The end value in the field's JSON form: a number, `{"X": 96, "Y": 0}` or `"#rrggbbaa"`. Empty means `motion.DefaultMove` (96 to the right, relative) for a position and is an error for any other field. |
| `Relative` | Add `Value` to the value the field has when the tween starts (default true), so every instance of a prefab moves from where it is placed. Colors are always absolute. |
| `Seconds`, `Ease`, `Delay` | Duration of one run (default 2), the ease (default `InOutSine`) and the wait before it starts. |
| `Loop` | `PingPong` (to the end value and back, forever; the default), `Once` (stay at the end value) or `Restart` (jump back and run again, forever). |

The position of an object depends on what it has, which `motion.FieldFor` returns: `KinematicTarget.Target` for a body driven by tweens (riders are carried, [physics](physics.md#kinematictarget-tweened-platforms)), `Parent.Local.Pos` for a child the hierarchy places from its parent (it moves relative to the parent, [hierarchy](hierarchy.md)), else `Transform.Pos`.

```json
{"id": "lift", "components": {
  "Transform": {"Pos": {"X": 40, "Y": 120}},
  "TweenMotion": {"Value": {"X": 0, "Y": -64}, "Seconds": 3}
}}
```

Behavior:

- The system starts the tween once, when it first sees the component. A field edited during Play does not restart it; assigning a new `motion.Tween` does, and so do Stop and Play in the editor. Nothing moves in edit mode. To preview a motion, open the prefab and press Play: the prefab stage runs it on the prefab alone, and Stop puts the prefab back ([stages](editor.md#stages)).
- It uses the engine's own lenses for `Transform.Pos`, `Transform.Scale`, `Transform.Rot`, `Sprite.Tint` and `KinematicTarget.Target`, and one shared field lens for every other field, as scripts do ([Fields by path](#fields-by-path)). A tween of the same field started by Go code or a script overwrites it, and the other way round. A field of a component that an editor built from its GOD schema works too, without the game's code ([editor](editor.md#prefabs-without-the-games-build)).
- A tween that cannot start is reported once through `game.Config.OnAssetError` (default: the log) and is not retried: a field that names no component or field, a field that is not a float, `Vec2` or `Color`, an object without that component, a `Value` of the wrong shape, and two position cases of kinematic bodies. A kinematic body needs `KinematicTarget` ("Driven by tweens"), or the tween would teleport it. A kinematic body on a child the hierarchy places is refused, because physics moves it and the hierarchy places it again ([hierarchy](hierarchy.md#limits)).
- `motion.Check(field)` tells a tool whether a `Field` can be tweened. A tick allocates nothing once the tweens have started.

## Callbacks and their cost

`OnDone(f)` runs when the tween finishes by itself or through `Complete`, never for killed tweens or dead targets. Callbacks run after every tween has advanced for the tick, so a callback may start and kill tweens, including on the same entity:

```go
tween.To(tw, door, tween.Pos, open, 0.5).OnDone(func() { tween.To(tw, door, tween.Pos, closed, 0.5).Delay(2) })
```

A function without captures costs nothing. A closure that captures variables allocates once, when it is created; the tick itself allocates nothing. The same holds for `EaseFunc`.

`DespawnOnDone` queues the delete on the World's `system.Commands`, which the schedule applies after the stage.

## Dead targets

A tween whose entity was deleted, or no longer has the component, is dropped in the next tick: no value is written, `OnDone` does not run, and the rest of its sequence is killed. A tween started on a dead entity is dropped the same way. Nothing panics, so a system can delete an entity without killing its tweens first.

A tween writes its field in place. Collision does not notice that for a `Static` collider ([static colliders](collision.md#static-colliders)): tween a collider that is not `Static`, or call `Space.StaticsChanged()` in `OnDone`.

## Pause and the editor

The engine runs `tween.System` first in the camera stage ([tick order](engine.md#tick-order)): a tween started by a game system runs in the same tick, and the follow camera sees the tweened position. `Transform.Prev` was recorded before, so tweened movement is interpolated like any other.

Tweens follow the game [clock](engine.md#time): they advance by the scaled tick, so they slow down in slow motion and stop at scale 0 or under a `PauseTime` scene; those started with `Unscaled()` advance by the real tick. They run in the camera stage, so they stop while a Tool pauses the game (`game.TickPause`, the editor's edit mode) and keep running under `Engine.Hold` ([what runs when](engine.md#what-runs-when)). The editor's Stop clears every tween before it calls `Config.OnReset`, so nothing started during Play keeps animating the level. Loading a room clears nothing: tweens on persistent entities keep running, and tweens on deleted room entities end as dead targets.

Without a `game.Engine`, create `tween.New(w)` and run `tween.NewSystem(tw)` in your schedule, or call `tw.Update(dt, unscaled)` yourself (the same value twice when you have no time scale).

Tweens use no randomness and no wall clock: the same ticks give the same values.

## Performance

A running tween is a row in its lens's pool: per tick it costs one component lookup (through a view the pool holds), one ease and one lerp. `Update` allocates nothing once the pools have grown, and `To` plus its options allocate nothing once the pools, the ID table and the overwrite map have room. Benchmarks are in [README.md](README.md#performance).

A [field lens](#fields-by-path) allocates nothing either. `BenchmarkLensKinds` in `tween/bench_test.go` compares it with a typed lens of the same field; the numbers are in [simulation.md](../../design/simulation.md#tweens).

## Panics

| Panic | Cause |
| --- | --- |
| `tween: nil lens` | `To`, `From`, `ToField`, `FromField`, `KillLens` or `KillField` with a nil lens |
| `tween: nil lens function` | `NewLens` with a nil `get` or `lerp`, `NewFieldLens` with a nil `lerp` |
| `tween: field lens <name> used on a component of type <type>` | A `FieldLens` whose component ID is not the ID of the type its path was resolved in, on its first tick |
| `tween: Param index out of range: <i>` | `Param(i)` with `i` outside 0..3 |
| `tween: negative speed: <f>` | `Speed` with a negative factor |
| `tween: nil world` | `New(nil)` |
| `tween: nil Tweens` | `NewSystem(nil)` |
| `motion: nil Tweens` | `motion.NewSystem` with a nil `Tweens` |
| `motion: field <name> is a <kind>, not a <kind>` | `Target.StartFloat32`, `StartFloat64`, `StartVec2` or `StartColor` on a target of another kind (`motion.TargetOf` reports the kind) |
