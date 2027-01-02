# Follow camera

Package `camera` moves the [`render.Camera`](rendering.md#camera) after one entity. Give the entity a `camera.Target`, choose a follow mode, and set world bounds if you want them. The camera follows the entity, and interpolation between ticks works as usual. `game.Engine` runs the system for you, so you don't write a camera system yourself.

## Quick start

```go
e := game.New(game.Config{
	CameraRig: camera.Rig{Mode: camera.FollowSmooth},
})
hero := ecs.NewEntity2(e.World(), gfx.Transform{}, gfx.Sprite{ /* ... */ })
ecs.SetComp(e.World(), hero, camera.Target{})

// LoadRoom does this for you when a room spawns:
e.CameraRig().Bounds = r.Bounds() // keep the view inside the room
e.CameraRig().Snap()                  // the hero was just placed: jump, don't sweep
```

`Engine.CameraRig()` returns the `*camera.Rig`, which is also the World resource `*camera.Rig`. Change any of its fields at any time, from a system or from a tool. With no `Target` entity the system does not move the camera, so a game that moves it itself is not affected. The exceptions are the [static mode](#static-camera) and a [zoom policy](#zoom-policy), which you turn on yourself.

## Target

`camera.Target{Offset, Priority}` is a Game Object component with the key `CameraTarget`: add it to the hero in a room or prefab, or with `ecs.SetComp`. The entity also needs a `gfx.Transform`.

- The camera aims at `Transform.Pos + Offset`, for example a point above a character's feet.
- If several entities have a `Target`, the highest `Priority` wins. Among equal priorities, the entity with the lowest `ecs.Entity` ID wins, so the choice doesn't change when entities move between archetypes.
- When the camera switches from one target to another, it doesn't jump. The smooth motions ease over to the new target; the hard motion moves there in one tick.

## Modes

A tick runs a small pipeline:

1. The **goal** is the target's position plus `Offset`.
2. The optional **look-ahead** and **dead-zone** stages reshape the goal.
3. A **motion** moves the Rig's follow position toward the reshaped goal.
4. `Camera.Pos` becomes the follow position, clamped to `Bounds` (or to [`Reach`](#bounds)).

Each `FollowMode` is a preset of this pipeline. `DeadZone.On` and `LookAhead.On` add their stage to any preset.

| `Rig.Mode` | Look-ahead | Dead zone | Motion | Use it for |
| --- | --- | --- | --- | --- |
| `default` (or `""`) | – | – | hard | Locked on the target |
| `smooth` | – | – | smooth | A soft follow; the usual choice |
| `deadzone` | – | on | hard | Platformers: small moves don't scroll the view |
| `spring` | – | – | spring | A springy, physical feel; overshoots when under-damped |
| `lookahead` | on | – | smooth | Fast movers: show more of where the target is heading |
| `static` | – | – | `Blend` | A fixed camera: it ignores the target and sits at the center of `Bounds` ([static camera](#static-camera)) |

An unknown mode panics with `camera: unknown follow mode "x"`. `game.New` calls `Config.CameraRig.Check()`, which panics with this message and the ones of [axes](#following-one-axis), [zoom](#zoom-policy) and [blend](#blending), and `System.Run` panics if any of them is changed to an unknown value later. `FollowMode.Check()` runs the same test for the mode.

### Parameters and defaults

A zero field uses the default in this table.

| Field | Default | Meaning |
| --- | --- | --- |
| `Smooth.Time` | 150 ms | Time constant of the smooth motion. After `Time`, the camera has covered 63% of a jump. Each tick covers `1 - exp(-dt/Time)` of the remaining distance, so the motion is the same at any tick rate. |
| `DeadZone.HalfSize` | (32, 24) | Half the size of the dead-zone window, in world units. It doesn't scale with `Zoom`. |
| `Spring.Frequency` | 2 Hz | Natural frequency of the spring. Higher is stiffer. |
| `Spring.Damping` | 1 | Damping ratio. 1 is critical: the fastest approach without overshoot. Below 1 overshoots; above 1 is sluggish. The spring is solved in closed form, so it is stable at any tick rate. |
| `LookAhead.Distance` | 48 | How far ahead of the target the goal moves, in world units. |
| `LookAhead.Time` | 300 ms | Easing time of the look offset, both toward the direction of motion and back to zero. |
| `LookAhead.MinSpeed` | 1 unit/s | Below this target speed the look offset returns to zero. |
| `TeleportDistance` | 0 (off) | Snap when the goal is further than this from the follow position. |
| `Bounds` | zero `Rect` (unbounded) | The world rectangle the view must stay inside. |
| `Reach` | zero `Rect` (use `Bounds`) | The rectangle the view must stay inside when it is not `Bounds` ([bounds](#bounds)). |
| `Axes` | `both` | The axes that follow the target ([axes](#following-one-axis)). |
| `Zoom` | manual | The zoom policy ([zoom](#zoom-policy)). |
| `Blend` | 0 (off) | Easing time of bounds and zoom changes ([blending](#blending)). |

How the stages work:

- **Dead zone**: the stage keeps a window center. The center stays still while the goal is inside `±HalfSize` around it. When the goal leaves the window, the center moves just enough to put the goal back on the window's edge. With the hard motion the camera sits on the window center; with smooth or spring it eases toward it.
- **Look-ahead**: the target's velocity is `(Transform.Pos - Transform.PrevPose().Pos) / dt`. The look offset eases toward `Distance` in that direction.
- When a stage is turned off, its state goes back to neutral: no look offset, and the window centered on the goal.
- A tick with `dt <= 0` moves nothing.

### Combining stages

```go
rig := camera.Rig{
	Mode:      camera.FollowSmooth,
	DeadZone:  camera.DeadZone{On: true, HalfSize: gfx.Vec2{X: 24, Y: 16}},
	LookAhead: camera.LookAhead{On: true, Distance: 32},
}
```

This camera eases after the target, ignores small moves inside the dead zone, and looks ahead in the direction of motion. The tested version is `ExampleRig` in [camera/example_test.go](../../../runtime/camera/example_test.go).

## Bounds

After the motion, the camera is clamped so that the view stays inside `Rig.Bounds` (eased by [`Blend`](#blending) when it changes). The view's half size is the viewport size (`Camera.ViewportRect`, so a custom `Viewport` counts) divided by `2*Zoom`. If `Bounds` is smaller than the view on an axis, the camera is centered on `Bounds` on that axis. `Rotation` is ignored when clamping.

`Rig.Reach` lets the view run past the room it is in, for example into a second room loaded beside it. When it is set, the view is clamped to `Reach` instead of `Bounds`, eased by `Blend` in the same way. Everything else keeps reading `Bounds`: the fit zoom modes, the [static camera](#static-camera) and the center of a [locked axis](#following-one-axis). The engine clears `Reach` when the camera enters a room.

For a room the engine sets the bounds when it spawns ([world camera](worlds.md#camera)). To set them yourself:

- `game.Room.Bounds()` is the room's rectangle in world coordinates. It is the zero `Rect` until `Room.Spawned()`.
- `tilemap.Map.Bounds()` is one map's rectangle in map pixels ([tilemaps.md](tilemaps.md#query-api)).

The clamp only changes the output, `Camera.Pos`. The Rig keeps its own unclamped follow position, and the next tick continues from that position. So the spring doesn't build up speed against an edge, and the camera leaves the edge as soon as the target moves away from it.

## Static camera

`FollowStatic` (`"static"`) is for games and rooms where the camera does not follow anything, such as a single-screen puzzle room:

```go
e.CameraRig().Mode = camera.FollowStatic
e.CameraRig().Bounds = r.Bounds() // the camera sits at the center of the bounds
```

- The camera sits at the center of `Rig.Bounds`. For a room of a [world](worlds.md#camera) that is the room's center.
- To place it somewhere else, set `Rig.Anchor` to the point at the center of the view, in world units, and `Rig.Anchored` to true. In a world file the room's [`camera.anchor`](worlds.md#camera) does that, and in the room view of the editor you drag the cross.
- It ignores the `Target`, and moves the camera with or without one. This is the one mode in which the rig moves the camera when there is no `Target`.
- With zero `Bounds` the camera stays where it is.
- The view is still clamped to the bounds, and the [shake](#shake) still applies.
- `Blend` eases the move when the bounds or the anchor change; with `Blend` zero the camera jumps.
- The dead zone and look-ahead stages are off.

## Camera zones

A zone gives a part of a room a camera of its own: a boss arena the view does not leave, a cave that is zoomed out, a puzzle that stands still. It is an object with a `Transform` and a `CameraZone` (the preset Camera zone), so you place, resize and copy it like any other object:

```json
{
  "id": "arena",
  "components": {
    "Transform": { "Pos": { "X": 400, "Y": 100 } },
    "CameraZone": { "Size": { "X": 320, "Y": 180 }, "Zoom": 1.5 }
  }
}
```

| Field | Zero value | Meaning |
| --- | --- | --- |
| `Size` | | Width and height of the area, from `Transform.Pos`, its top-left corner. Rotation and scale are ignored. Without a size the zone does nothing |
| `Mode` | the room's | The [follow mode](#modes) inside. `static` shows the center of the zone |
| `Axes` | the room's | The [axes](#following-one-axis) the camera follows inside |
| `ZoomMode` | the room's | The [zoom mode](#zoom-policy) inside. `fit`, `fill`, `fit-width` and `fit-height` use the size of the zone, or of the room with `Free` |
| `Zoom` | | The zoom of the mode `fixed`. Without a `ZoomMode`, a `Zoom` above 0 is a fixed zoom |
| `WholeZoom` | `false` | Rounds the zone's zoom to a whole number, like `Zoom.Integer` |
| `Free` | `false` | `false` keeps the view inside the zone, `true` inside the room as everywhere else |
| `Time` | 0.5 | Seconds the camera takes to move in and out. A negative time jumps |
| `Priority` | 0 | Picks among zones that overlap; higher wins |
| `SmoothTime` | the room's | Seconds of the smooth motion, for the modes `smooth` and `lookahead` |
| `SpringFrequency`, `SpringDamping` | the room's | The spring of the mode `spring` |
| `DeadZone`, `LookAhead` | the room's | `on` adds the stage to the mode, `off` takes the room's away |
| `DeadZoneSize` | the room's | Width and height of the dead zone |
| `LookAheadDistance`, `LookAheadTime`, `LookAheadMinSpeed` | the room's | How far, how fast and from which speed on the camera looks ahead |

The last rows are the [stages](#modes) of the follow camera with the units of the [world file](worlds.md#camera). A number of 0 keeps the room's, so a zone can't set one of them to 0. The world file's `blend` has no field here, because a zone has `Time`; nor has the teleport distance, which is about the target and not about a place.

- **Inside** is where the `Transform.Pos` of the followed `CameraTarget` is. The camera leaves the zone when the target is 4 units past its edge, so standing on the edge does not flip it.
- **Several zones.** The highest `Priority` wins, then the smaller area, then the lower entity id.
- **Moving in and out** is a [glide](#snapping): position and zoom arrive together, in every mode. A room that is entered inside a zone shows the zone at once.
- **A zone smaller than the view** is centered in it, so for an arena or a puzzle of one screen the size is enough.
- **The current room.** A zone counts in the room its center is in. At an [open border](rooms.md#open-borders) the view keeps to the zone and does not reach into the next room.
- **From code.** Move, change, add or delete a zone at any time; the view goes along with one that moves. In a script it is `e.CameraZone`. Without a target the camera keeps its zone.
- **Order.** A zone goes over the room's [camera block](worlds.md#camera), and [`SetFollow`](#changing-the-camera-while-the-game-runs) over the zone. `Rig.Bounds` that the game set come back after the zone. Settings it wrote to the rig itself don't: use `SetFollow` or `Engine.SetCameraBase`.
- **`Camera.Zoom`** of a game that sets the zoom itself is back after a zone with a zoom of its own.
- **Mistakes.** A zone with an unknown value, such as a `Mode` that does not exist, a `fixed` zoom mode without a `Zoom` or a negative number is ignored and reported once to `Config.OnAssetError`.

The engine applies zones right before the follow camera, for a room of a world with or without the room director. `Config.NoRoomCamera` turns them off. Without `game.Engine`, `Zone.Rect` and `Zone.Over(settings, area)` are the parts to build on, `System.Followed()` is the target's position and `System.FollowedEntity()` the target.

### Which zone the camera is in

A game can ask for the zone and hear of a change, for example to sound an alarm or to close a door. It gets the camera's own choice, with the priority and the 4 units at the edge.

| | Scripts | Go |
| --- | --- | --- |
| The zone now | `camera.Zone()`, nil for none | `Engine.CameraZone()` returns the zone and the target, the zero `Entity` for none |
| The camera goes in | `ZoneEnter(self, other)` of a [behavior](scripting.md#behaviors) | the event `camera.ZoneEntered{Zone, Target}` |
| The camera goes out | `ZoneLeave(self, other)` of a behavior | the event `camera.ZoneLeft{Zone, Target}` |

A behavior on the zone closes the door that its parameter names. The door's `Collider` starts as a `Sensor`, which lets the hero through:

```go
package behavior

var Door Entity
var Alarm Sound

func ZoneEnter(self, hero) {
	Door.Collider.Sensor = false
	sound.Play(Alarm)
}

func ZoneLeave(self, hero) { Door.Collider.Sensor = true }
```

Both functions run on the zone, with the followed entity as `other`, and on the followed entity, with the zone. In Go, read the events with a [`system.EventReader`](https://github.com/weakpixel/ecs/blob/main/doc/api-systems.md#events):

```go
entered := system.NewEventReader[camera.ZoneEntered](e.World())
e.AddSystem(game.StageSimulate, "boss music", func(ctx *game.Context) {
	for ev := range entered.Read() {
		startMusic(ev.Zone)
	}
})
```

- **One tick later.** The engine picks the zone right before the camera moves, after `Simulate`. A script or a system in `Simulate` gets the answer of the tick before.
- **From one zone into another** is a leave and then an enter. A zone that moves or changes its settings sends nothing.
- **The target of the leave** is the one of the enter. If the camera follows another entity in the meantime that is in the same zone, nothing is sent.
- **A transition** holds `Simulate`, and its events may be over when the game goes on. The behavior functions run then all the same. A Go system compares `Engine.CameraZone()` with the zone it knows.
- **A zone that is gone,** because its room was unloaded or something despawned it, gets no `ZoneLeave` itself, only `Despawn`. The followed entity gets it, with a dead zone: check `world.Alive(zone)` before reading a component.
- **Without the camera.** For an area that has nothing to do with the camera, use a [sensor](collision.md) instead.

## Following one axis

`Rig.Axes` limits the axes that follow the target:

| `Rig.Axes` | The camera |
| --- | --- |
| `both` (or `""`) | Follows the target on both axes |
| `x` | Follows on X only. Y is locked |
| `y` | Follows on Y only. X is locked |

A locked axis sits at the center of `Bounds` on that axis, for example a side-scroller whose camera never scrolls up or down. With zero `Bounds` it keeps the value the camera has. The lock replaces the goal's locked component, so the motion, the dead zone and the look-ahead work as before, and changing `Axes` eases like a change of target. An unknown value panics with `camera: unknown follow axes "x"`; `FollowAxes.Check()` runs the same test.

## Zoom policy

By default the rig never writes `Camera.Zoom`: it is the game's. `Rig.Zoom` can hand it to the rig:

| `Zoom.Mode` | `Camera.Zoom` is |
| --- | --- |
| `manual` (or `""`) | the game's; the rig leaves it alone |
| `fixed` | `Zoom.Value`, which must be positive |
| `fit` | the largest zoom that shows all of `Bounds`; on the other axis more than the bounds shows |
| `fill` | the smallest zoom at which `Bounds` covers the whole viewport; one axis of the bounds is cropped |
| `fit-width` | the zoom at which the width of `Bounds` fills the viewport |
| `fit-height` | the same for the height |

```go
e.CameraRig().Zoom = camera.Zoom{Mode: camera.ZoomFit, Integer: true}
```

- **Integer.** `Zoom.Integer` rounds down to a whole zoom, and a zoom below 1 down to `1/n`, so pixel art keeps a regular pixel grid. It applies to every mode but `manual`.
- **The viewport.** The fit modes use the viewport size (`Camera.ViewportRect`, so a custom `Viewport` counts) and are computed every tick, so a window resize is followed.
- **No bounds.** A fit mode with zero (or empty) `Bounds` leaves the zoom alone.
- **No target needed.** The zoom is written every tick, with or without a `Target`.
- **The clamp.** The rig writes the zoom before it clamps, so the clamp of the same tick uses it.
- **Preview.** `Zoom.For(bounds, viewSize)` returns the zoom a policy asks for (0 for "leave it alone"), for tools. It does not allocate.

An unknown mode panics with `camera: unknown zoom mode "x"`, and `fixed` without a positive `Value` with `camera: fixed zoom needs a positive Value`; `Zoom.Check()` runs the same tests.

## Blending

`Rig.Blend` makes changes of `Bounds` and of the zoom policy's value glide instead of jump: each tick covers `1 - exp(-dt/Blend)` of the remaining change, the same motion at any tick rate (the zoom eases linearly, the bounds edge by edge). It is also the time of the static camera's move.

- Zero (the default) means no easing: a change applies at once.
- A [snap](#snapping), the first tick, and a change to or from zero `Bounds` jump, because there is nothing finite to ease from or to.
- A zoom policy that takes over from `manual` eases from the game's zoom.
- `Rig.Bounds` and `Rig.Zoom` stay the values you write; the rig keeps the eased values to itself. A negative `Blend` panics with `camera: negative Blend` in `Settings.Check`.

## Settings

`camera.Settings{Mode, Axes, Anchor, Anchored, Zoom, Blend, Smooth, DeadZone, Spring, LookAhead, TeleportDistance}` is the part of the Rig that says how the camera behaves, as opposed to its state, `Bounds` and `Shake`. `Rig.Settings()` reads it and `Rig.SetSettings(s)` writes it without touching anything else, so the camera does not jump. `Settings.Check()` and `Rig.Check()` panic with the messages above; `SetSettings` checks first and then changes nothing.

A [world file](worlds.md#camera) sets these per world and per room, and the engine applies them with `SetSettings` when a room spawns. Everything above stays usable from code with no world at all.

## Snapping

This section is about jumping to the goal. Rounding the drawn view to whole pixels for pixel art is `render.Camera.PixelSnap` ([rendering.md](rendering.md#pixel-perfect-pixel-art)); it works with every follow mode.

A snap moves the camera straight to the goal. It clears the camera's previous view (`Camera.Jump`), so the rendered frame doesn't sweep across the room, and it resets the stages: the window moves to the goal, and the spring velocity and look offset become zero. It also makes the eased bounds and zoom jump ([`Blend`](#blending)). A snap happens:

- on the next tick after `Rig.Snap()`. Call it after a teleport or a room load.
- on the first tick with a target after a tick without one, for example the first tick of the game, or a room reload that spawns the target again.
- when the goal is further than `TeleportDistance` from the follow position.

**Gliding.** `Rig.Glide(d)` is a snap that takes its time: the camera moves within `d` from where it is to where the rig puts it, position and zoom, slowly at both ends and in every mode. Change the bounds or the settings first, then call it. `Rig.Gliding()` reports whether one runs, and `Snap()` ends it. `Rig.Pending()` reports whether a snap or a glide waits for the next tick. The [room director](rooms.md#open-borders) slides from room to room with it.

## Shake

The Rig has a built-in, trauma-based screen shake. Call `AddTrauma` from any system when something hits:

```go
e.CameraRig().AddTrauma(0.4) // a hit; an explosion might add 0.8
```

- **Trauma** is a number in [0, 1]. `AddTrauma(t)` adds `t` and clamps the sum, so several hits add up; a negative `t` reduces it. `Trauma()` returns the current value, and `StopShake()` sets it to 0.
- Trauma falls by `Shake.Decay` per second. The shake strength is `trauma^Exponent`, so small hits barely move the view and big hits shake hard.
- The offset is `MaxOffset` times the strength times smooth noise, a separate curve per axis. The noise is deterministic: the same hits give the same shake on every run.

Configure it in `Rig.Shake`. A zero field uses the default in this table.

| Field | Default | Meaning |
| --- | --- | --- |
| `MaxOffset` | (6, 6) | The offset at full shake, per axis, in world units. |
| `MaxAngle` | 0 (no rotation) | The rotation at full shake, in radians. |
| `Frequency` | 20 Hz | How fast the noise changes. Higher shakes faster. |
| `Decay` | 1 per second | Trauma lost per second. At 1, full trauma settles in one second. |
| `Exponent` | 2 | The shake strength is `trauma^Exponent`. |
| `InBounds` | false | Clamp the shaken view to `Bounds`. |
| `Off` | false | Turn the shake off, for example as an accessibility setting. `AddTrauma` still counts and trauma still decays, but the camera doesn't move. |

How the shake fits the rest of the camera:

- **Bounds.** By default the shake is added after the bounds clamp, so it stays visible at a room edge and the view can leave `Bounds` by up to `MaxOffset`. With `InBounds` the shaken view is clamped: it never shows outside the room, but the shake flattens against an edge.
- **The follow position is never shaken.** The Rig's stages and motions continue from the unshaken position, so a shake doesn't disturb the spring, the dead zone or the look-ahead. A snap keeps a running shake.
- **Rotation.** With a non-zero `MaxAngle` the shake changes `Camera.Rotation` by the difference to the last tick's angle, so a rotation the game set stays. `Camera.PixelSnap` is ignored while the view is rotated, so pixel art looks best without rotation.
- **Without a target** the system moves `Camera.Pos` only by the change of the shake offset. A camera the game moves itself shakes too, and ends where it started.
- **Time.** The shake runs in the camera stage, so it keeps running under `Engine.Hold` and freezes while a `game.Tool` pauses the game ([what runs when](engine.md#what-runs-when)). Like the follow smoothing, it runs on the scaled tick of the game [clock](engine.md#time): it slows down in slow motion and stands still at time scale 0 (a hit-stop) or under a `PauseTime` scene. The editor's Stop calls `StopShake`.

## Other camera-stage systems

In `game.Engine`, `camera.System` is the first runner of `StageCamera`, so your camera systems run after it and see the followed position:

- **Add an offset** to `Camera.Pos`. A screen shake is built in ([Shake](#shake)), but your own offset system works as well. Offsets don't build up over ticks while there is a target, because the next tick starts again from the Rig's follow position.
- **Override `Camera.Pos`**: the override lasts for that tick only. To take the camera over for good, for example in a cutscene, remove the `Target` component, and add it back afterwards. The camera snaps when the target returns.
- **Change `Zoom`**: the clamp uses the zoom as it is when the follow system runs. A zoom change in a later system is clamped from the next tick on. With a [zoom policy](#zoom-policy) other than `manual` the rig writes `Camera.Zoom` every tick and overwrites a change of an earlier system; set `Rig.Zoom` instead.

When a `game.Tool` pauses the game, the camera stage is skipped like every other game stage.

## In scripts

The `camera` namespace calls the rig: `camera.AddTrauma(0.2)`, `camera.Snap()`, `camera.SetBounds(rect.XYWH(0, 0, w, h))`, `camera.Pos()`, `camera.Zoom()`, `camera.SetZoom(2)` and `camera.Follow(e)`, which moves the `camera.Target` to `e` at the end of the stage. See [scripting](scripting.md#engine-namespaces).

### What the camera shows

`camera.ViewSize()` is the width and height of the world that the camera shows, and `camera.View()` the rectangle. Both follow the zoom and the size of the game's screen, so use them in place of half the screen in numbers:

```go
// Keeps a storm cloud just outside the right edge of the view.
view := camera.ViewSize()
self.Transform.Pos.X = camera.Pos().X + view.X/2 + 16
```

In `Simulate` they are the view of the tick before, like `camera.Pos()`, because the camera moves after the game. `ViewSize` allocates nothing; `View` makes a new `Rect`. A rotation does not count.

### Changing the camera while the game runs

`camera.SetFollow(dict)` changes how the camera follows, with the names and units of the [camera block](worlds.md#camera) of a world. A dash that looks further ahead:

```go
func startDash() {
	camera.SetFollow(dict{"lookAhead": dict{"on": true, "distance": 96, "time": 0.1}})
}

func endDash() { camera.ResetFollow() }
```

- It goes over the settings of the game, the world, the room and a [zone](#camera-zones). Fields the dict leaves out stay as they are.
- Calls add up, and `camera.ResetFollow()` takes all of them back, so a script need not know the values before.
- The camera does not jump: the look-ahead eases by its own `time`, and the zoom by `blend`.
- It stays when the hero goes to another room, and ends with the world: another world, a restarted one and Stop in the editor begin without it.
- An unknown name or a wrong value is a script error that names it. `anchor` belongs to a room, so it is an error here.
- It makes a dict, which allocates. Call it when something starts or ends, not in every tick.

In Go it is `Engine.SetCameraFollow(worldfile.Camera)` and `Engine.ResetCameraFollow()`.

## Without game.Engine

The system only assigns `Camera.Pos` and, while a rotating shake runs, `Rotation`, and clears `Camera.Prev` when it snaps. Something earlier in the tick must call `Camera.Snapshot`, as the engine's snapshot stage does. The world needs the resources `*render.Camera` and `*extract.Screen`. `System.Init` creates a zero `*camera.Rig` resource if there isn't one. `Init` caches all three resources, so set them before the first `Run`.

```go
s.AddStage("snapshot", extract.NewSnapshotTransforms(w).Run,
	func(*system.Context) { cam.Snapshot() })
// ... input and simulation stages ...
s.AddStage("camera")
s.AddRunner(camera.NewSystem(w))
```

The full version is `ExampleSystem` in [camera/example_test.go](../../../runtime/camera/example_test.go).

## Tuning tips

- Start with `smooth` and tune `Smooth.Time`: 0.1 s is snappy, 0.3 s is floaty. At 60 TPS, the old per-tick `Lerp(target, 0.1)` is about `Time` 0.16 s.
- In platformers, use `deadzone`. Add `smooth` motion with `DeadZone.On` so the camera doesn't jerk when the target reaches the window's edge.
- In a fast top-down game, use `lookahead`. Raise `LookAhead.Time` if the view swings too much when the target turns.
- For a `spring` that bounces, set `Damping` to about 0.5. For a heavy feel, lower `Frequency`.
- Set `TeleportDistance` to about one screen width if the target can teleport and the game doesn't call `Snap`.

## Costs

`System.Run` makes no allocations, also while shaking; `TestSystemRunDoesNotAllocate` checks this for every mode. Each tick it visits every `Target` entity once to pick one, so keep the number of targets small.
