# Rooms and transitions

Package `room` moves the game between the rooms of its [worlds](worlds.md). You place exits and spawn points in the world editor; when the hero walks into an exit, the director covers the screen with a transition, swaps the rooms, puts the hero on the spawn point and uncovers the screen. Code can do the same with `GoTo`. Rooms with [open borders](#open-borders) need none of that: the hero walks across the edge and the camera scrolls into the next room.

Rooms are opt-in: `game` never imports `room`, and a game that does not call `room.Install` pays nothing.

- [Setup](#setup)
- [Exits, spawns and travelers](#exits-spawns-and-travelers)
- [Going to a room from code](#going-to-a-room-from-code)
- [What happens in a transition](#what-happens-in-a-transition)
- [Open borders](#open-borders)
- [Rooms that remember](#rooms-that-remember)
- [Several worlds](#several-worlds)
- [Custom transitions](#custom-transitions)
- [Config](#config)
- [From scripts](#from-scripts)
- [Not covered](#not-covered)

## Setup

Install the director once, before the first `Update`, and enter the first room:

```go
e := game.New(cfg)
rooms := room.Install(e, room.Config{
	// Per-room setup after each swap, while the screen is still covered.
	OnEnter: func(ev room.Entered) {
		log.Printf("entered %s at %q", ev.To, ev.Spawn)
	},
})
rooms.Start("forest/forest.world.json", "", "start") // the default room, at the spawn "start", no visual transition
```

The hero is a traveler:

```go
hero := ecs.NewEntity2(e.World(), gfx.Transform{}, room.Traveler{})
```

## Exits, spawns and travelers

| Component | Fields | Meaning |
| --- | --- | --- |
| `RoomExit` | `Target`, `World`, `Spawn`, `Size`, `Trigger`, `Action`, `Transition` | An area that sends the travelers to the room `Target` (a room id; `""` is the current room), onto the spawn `Spawn`. `World` names [another world](#several-worlds) (`""`: the current one) |
| `SpawnPoint` | `Name` | An arrival point at the entity's `Transform.Pos` |
| `Remember` | `Components` | The room [remembers](#rooms-that-remember) the object while it is unloaded |
| `RoomTraveler` | none | Triggers exits, is moved to the spawn and goes along to the next room of the world, with everything attached below it (`Parent`, such as the parts of its prefab) and the assets its components use. The hero is one |

An exit is an object with a `Transform` and a `RoomExit`, a spawn point one with a `Transform` and a `SpawnPoint` (the Room exit and Spawn point presets). In a room of the world file:

```json
{ "id": "cave-door", "layer": "actors", "components": {
    "Transform": { "Pos": { "X": 560, "Y": 292 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
    "RoomExit": { "Target": "cave-1", "Spawn": "cave-entry", "Size": { "X": 16, "Y": 16 },
                   "Trigger": 0, "Action": "", "Transition": "iris" } } },
{ "id": "from-cave", "layer": "actors", "components": {
    "Transform": { "Pos": { "X": 568, "Y": 330 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
    "SpawnPoint": { "Name": "from-cave" } } }
```

Like any object, an exit can carry more components: a `Sprite` for a visible door, a `ParticleEmitter` for a glow.

- **The area** is the rectangle from `Transform.Pos` (its top-left corner) with `Size`. Rotation and scale are ignored.
- **`Trigger` 0 (`room.OnEnter`)** fires when a traveler walks in: it is inside this tick and was outside before (`PrevPose().Pos`, the position at the start of the tick; a traveler created inside an exit has none, so it has not walked in). A traveler that arrives on a spawn inside an exit does not leave again at once; it has to walk out and back in.
- **`Trigger` 1 (`room.OnAction`)** fires when a traveler inside the area presses the input action named `Action` (a door that needs a button). The press is read from the traveler's `gfx.PlayerSlot` player, or player 0. An action the game did not declare goes to `OnError` once.
- **`Transition`** names a registered transition; `""` uses the default (`"fade"` unless `Config.Default` says otherwise). An unknown name uses the default and goes to `OnError` once.
- **Spawn lookup:** the `SpawnPoint` of the target room with that name, or else one your code made; the spawn points of other loaded rooms do not count. An unknown name goes to `OnError` and leaves the travelers where they were. An empty name leaves them there without an error, for a room without a hero such as a menu.
- **Coming back:** a traveler placed in a room, and what is attached to it, is not spawned a second time when the game returns to that room. References from other objects of the room to it resolve to the living one. Once it is dead, the room spawns it again.
- **Debug shapes:** the director gives every exit a `gfx.DebugShape` rectangle of its size and every spawn a small circle, so the debug overlay (`Engine.SetDebug`) shows them and the level editor can pick them. The shapes are runtime-only and never saved.

## Going to a room from code

```go
rooms.GoTo("cave-1", "from-world")                                    // the default transition
rooms.GoTo("boss", "arena", room.With("iris"), room.Seconds(0.6, 0.4)) // cover in 0.6 s, uncover in 0.4 s
rooms.GoTo("", "checkpoint-2")                                        // same room: a teleport behind a fade
```

`GoTo` returns false and does nothing while a transition runs (`rooms.Busy()`). `rooms.Room()` is the current room's id, `rooms.Current()` the loaded `*game.Room` and `rooms.Phase()` the running phase. `rooms.EnteredTick()` is the tick (`Engine.Tick()`) of the last swap, for code that polls instead of reading the `Entered` event; `rooms.LastEntered()` and `rooms.LastLeft()` return the last event with a count, for a system that a transition held while the event passed. `Install` also sets the director as a World resource, so code that has only the World finds it with `ecs.GetResource[room.Rooms]` (scripts do). Problems found later (an unknown room, a room that fails to load, an unknown spawn) go to `Config.OnError` and leave the old room in place.

**Starting in any room.** `rooms.StartDirect(room.Place{World: key, Room: id}, spawn)` is `Start` for development: it opens a room somebody picked, which may be one the hero is not placed in. The hero arrives on `spawn`, else on the room's first spawn point, else in its middle. The screen is black until the room is there.

**Finding the hero.** When no `RoomTraveler` exists after a world was entered and its [script](worlds.md#the-world-script) ran, the director fetches the hero, with what is attached to it, from the world's default room. The hooks run for the entered room only, and a later visit to the default room makes no second hero. Without a hero there the room runs without one.

## What happens in a transition

| Phase | Progress | What the director does |
| --- | --- | --- |
| `Out` | 0 to 1 over the out time | Holds `StageSimulate` (`Engine.Hold`), so the hero cannot walk on |
| `Wait` | 1 | Loads the target room, which spawns only when its assets are loaded or have failed (`SpawnOptions.Complete`). Then, in the same tick: calls `OnLoad` for it and `OnLeave` for the old room, holds the travelers' assets in the director's own scope, takes the travelers and what is attached to them out of the old room, calls `OnUnload`, unloads it, calls `OnEnter` and sends the `Entered` event. Into [another world](#several-worlds) there are more steps. The new room gets its [camera settings](worlds.md#camera) and bounds at the swap, just before `OnEnter`, not when it spawns: every frame until the swap shows the old room, which a shader transition keeps as its still. Then the director places the travelers on the spawn (`Transform.Teleport`) and snaps the camera |
| `In` | 1 to 0 over the in time | Releases the hold at the end |

- Loading starts only once the screen is covered, because the new room spawns at its own world position and could show through a half-covered old room. Both rooms are loaded only during `Wait`, and no frame shows both: the new one spawns in the tick of the swap. The exception is a room with a component that names an asset beside an entity: that asset is only found at the spawn, and the swap waits for it.
- Times are simulation time. The durations are those of the `GoTo` call (`room.Seconds`), else the transition's own (`RegisterTimed`), else `Config.Out` and `Config.In`, 0.25 s each by default (`room.DefaultOut`, `room.DefaultIn`); `Start` uses the `"cut"` transition and no time.
- The input, camera and post stages keep running during a transition, so tweens advance and transitions can use them. `Config.KeepSimulating` keeps `StageSimulate` running too. The hold is engine-wide, so it holds the simulate systems of every scene, also of a menu pushed during the fade ([what runs when](engine.md#what-runs-when)).
- A scene that covers the director's scene (a pause menu with the default options) stops the director with it: the transition waits until the scene is popped.
- The director runs in `StagePost`. It does nothing but give exits and spawns their debug shapes while a `game.Tool` (the level editor) pauses the game. Transitions run on real time (`gfx.Time.Unscaled`), so the game's [time scale](engine.md#time) does not stretch them.

## Open borders

Two rooms whose rectangles share an edge can connect without an exit. Set `borders` in the [world file](worlds.md), for the whole world or for one room:

```json
{ "format": "weakpixel.world", "borders": "open", "rooms": [
  { "id": "meadow", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 } },
  { "id": "woods", "position": { "x": 320, "y": 0 }, "size": { "x": 640, "y": 192 } },
  { "id": "shrine", "position": { "x": 960, "y": 0 }, "size": { "x": 320, "y": 192 }, "borders": "closed" } ] }
```

Two rooms connect when both are open and share an edge of some length; a shared corner is not enough. Here the hero walks between `meadow` and `woods`, and gets into `shrine` only through an exit or `GoTo`. A traveler walks where your collision lets it: a closed border is not a wall. Rooms with open borders must not overlap; the director reports it to `OnError` once, and where they do, the room the hero is in wins.

**Loading.** The director loads a room that is reachable through open borders once it is within one screen of the view, one room at a time and the nearest first. It unloads a room that is more than two screens away, unless one of the room's objects is within one screen of the view, so an enemy that follows the hero does not vanish. Objects with [`ScreenSpace`](components.md#screenspace) do not count. A hero that reaches a room before it has spawned (a very fast one, or one your code moved) waits: `StageSimulate` is held until the room is there. A room that fails to load goes to `OnError` once and does not hold the game; it is tried again after it was out of range.

**Everything loaded runs.** The objects of all loaded rooms simulate, collide and draw, also before the hero has been in their room. An object that should wait compares its room with the current one: `rooms.Of(entity) == rooms.Current()`. If two connected rooms each have a placed hero, there are two; place it in one.

**The current room** is the one the hero is in: the traveler with a `CameraTarget`, else the traveler with the lowest entity id. It changes when the hero is 4 units past the edge, so standing on a border does not flip it. Outside every room the last one stays current.

**The moments of a room.** With a transition they all happen while the screen is covered; with open borders they are spread out:

| Moment | Hook | With open borders |
| --- | --- | --- |
| Load | `OnLoad(room)` | The room's objects exist, still out of sight. The hero may never get there |
| Leave | `OnLeave(ev)`, `Left` event | The hero is in the next room. The room it left is still loaded and runs |
| Enter | `OnEnter(ev)`, `Entered` event | Right after leave, with `Scrolled` set and `Spawn` empty. Nothing is covered or placed |
| Unload | `OnUnload(room)` | The room is far away. Its objects are deleted right after |

A room loads as in its file after an unload, except for the objects it [remembers](#rooms-that-remember). `OnUnload` and `OnLoad` are the places to save and bring back anything else.

**Camera.** The camera keeps its place at a border. It gets the new room's [camera settings](worlds.md#camera), or those of the [camera zone](camera.md#camera-zones) the hero is in, and its limits (`Rig.Reach`) extend through the open rooms beside the hero, at the hero's height or column, so the view runs across borders. Where the limits change, next to a higher or a shorter room, they move there within a moment, or as slowly as the `blend` of the settings says. A zoom mode such as `fit` fits the current room: give rooms of different sizes a `blend`, or use `fixed`. A room with the camera mode `static` shows itself alone. If `OnEnter` sets `CameraRig().Bounds`, those bounds hold and the view does not reach further.

**Screen by screen.** With `"borders": "slide"` the view stays inside the room the hero is in. When the hero crosses the edge, the game holds, the view slides over to the next room, and the game goes on. Everything else is as with `"open"`: loading ahead, the hooks and events, the two components of the hero. The value goes on the world or on one room, and both kinds mix: a crossing slides when either room is `slide`, and a `closed` room still connects to none.

- The slide takes half a second; `Config.Slide` changes that, and a negative value makes the view jump.
- Leave and enter happen when the slide starts. Behaviors get `RoomLeave` then too, and `RoomEnter` when the game goes on.
- `rooms.Busy()` is true during the slide: no exit fires and `GoTo` returns false.
- Rooms as large as the screen, or larger, look best. Beside a smaller room the screen has space left, and shows what is there.
- The hero is not moved: it stands 4 units inside the new room. Keep walls away from the inner side of an open edge.

**Backgrounds.** Layers that repeat or have a parallax fill the whole screen, so only those of the current room draw. They are lined up with the world, so the same sky in two rooms goes on without a seam. Different ones switch at the border.

**Together with transitions.** Exits and `GoTo` work as before. A target that is loaded already is used as it is, not loaded again; `GoTo` of the current room still loads it fresh. After placing the travelers, the transition waits for the connected rooms that the view shows. Rooms that connect to the new one stay loaded by the rules above, the others unload before `OnEnter`.

**The hero needs two components:** `RoomTraveler`, or the game does not notice that it walks into another room, and `CameraTarget`, or the camera stays behind. When one is missing for a second the director reports it to `OnError` once. A camera your code moves needs no `CameraTarget`, as long as it keeps the hero in view.

**In the editor** the overview marks open borders, and [Play](editor.md#modes) starts the director in the open room, so the hero walks into the next room as in the game. Install the director in the editor build too, and call `Start` only outside it.

**Cost.** Objects cost more than tiles, about half a millisecond each in a browser and a tenth of that in a native build. For a room that loads beside the current one the engine reads them ahead, for at most `Config.CommitBudget` (2 ms) of a tick, and the room then appears whole in one tick. So a room of 100 objects takes about 20 ticks to load and no tick is long. A transition, and a hero that reaches a room before it has loaded, read everything at once.

| Method | Returns |
| --- | --- |
| `rooms.Loaded()` | The rooms that have spawned, a copy |
| `rooms.At(pos)` | The loaded room at a world position, or nil |
| `rooms.Of(entity)` | The current room for a traveler and what is attached to it, the room an object was placed in, else the loaded room at the entity's position, or nil |
| `rooms.Scrolled()` | Whether the hero came into the current room across a border |

## Rooms that remember

A room is unloaded when the hero is far away, and spawns again from the world file. Give an object the component `Remember` (the feature *Remembered by the room*) to keep what happened to it:

- **An object that was deleted stays away.** A coin that was collected needs no code.
- **A script keeps the values of its [parameters](scripting.md#parameters)**, its exported top-level vars. They are set before `Spawn` runs:

```go
// A chest that stays open.
package behavior

var Open = false

func Spawn(self) {
	if Open {
		showOpen(self)
	}
}

func Enter(self, other) {
	if !Open && other.RoomTraveler != nil {
		Open = true
		showOpen(self)
	}
}

func showOpen(self) { self.Sprite.Tint = rgba(255, 220, 120, 255) }
```

- **`Components`** lists more components to keep as they are, by key: `"Remember": {"Components": ["Transform"]}` for a crate that stays where it was pushed, or the component of a Go game that holds its state.

The object needs an id, and in a prefab `Remember` belongs on the root. Everything else about the object is as in the file. In detail:

- **How long.** Until the game closes, also while the hero is in another world. `RestartWorld` forgets the world. `rooms.Forget()` (`room.Forget()` in scripts) forgets everything, for a new game, and `ForgetRoom(id)` one room of the current world. The rooms that are loaded at that moment do not save their state until they load again.
- **When.** The state is saved right after `OnUnload`, and when `GoTo` loads the current room again. It is back before `OnLoad`. Popping the scene of `Config.Scene` saves nothing.
- **Not kept:** entity parameters (`Entity`), a script's lowercase vars and data bag, and asset parameters that did not come from a key. Travelers and what hangs on them are not remembered: they go along.
- **References.** An entity field that names a deleted object is the zero entity. What was attached to it goes with it.
- **Components.** A `Transform` is kept relative to the room, and the render layer of a drawn component stays that of the file. An entity field must refer to an object of the same room. What cannot be saved goes to `OnError`, and the rest is kept.
- **Save files.** `rooms.Memory()` returns what the rooms remember as JSON, with the loaded rooms as they are now, and `rooms.SetMemory(data)` brings it back: call it before `Start` or `GoTo`.
- **In the editor** each Play starts with rooms that remember nothing.
- `Engine.LoadRoom` without the director remembers nothing.

## Several worlds

`GoTo` and an exit's `Target` name a room of the current world. To go to another world, name it too:

```go
rooms.GoTo("hall", "entry", room.InWorld("caves/caves.world.json")) // a room of another world
rooms.GoTo("", "entry", room.InWorld("caves/caves.world.json"))     // its default room
```

An exit does the same with `RoomExit.World`. `rooms.World()` is the current world's key and `Entered.World` the world entered.

**A new world starts empty.** The director deletes everything that lived in the old one: its rooms, the travelers, and what scripts, behaviors and `ctx.Spawn` made in it, also what outlived its room. In this order, behind the covered screen:

1. `OnLeave`, `OnLeaveWorld` and `Leave` of the old [world script](worlds.md#the-world-script) run, with the old world complete.
2. The new room spawns and installs its world's [layer table](worlds.md#the-layer-table), and everything of the old world goes.
3. `OnEnterWorld` and `Enter` of the new world's script run.
4. If there is no traveler yet, the director [fetches the hero](#going-to-a-room-from-code) from the default room.
5. `OnEnter` runs and the travelers are placed: on the spawn point, or without a name on the first one of the room, or else in its middle.

- **What stays.** Variables of script libraries, resources, and entities that Go code created itself (`ecs.NewEntity2`): those belong to the game. Such a traveler comes along, and keeps the `Layer` numbers it has, which may be another layer in the new world.
- **Scenes above close.** A [scene](engine.md#scenes) over the director's, such as a pause menu, is popped by the change, so a menu can lead to a title world. The first world of the game closes none.
- **Starting again.** `rooms.RestartWorld(room, spawn)` leaves the current world and enters it anew. `GoTo` with `InWorld` of the current world is a change of rooms.
- **Effects.** A room's [own layer effects](worlds.md#a-rooms-own-effects) show from the same tick, also between rooms of one world.
- **Errors.** An unknown room or world fails the transition: `room: GoTo "<world>#<room>": ...` goes to `OnError` and the old room stays.

## Custom transitions

A transition must cover the whole screen at progress 1, because the swap happens then. There are three ways to write one. `rooms.Register(name, t)` gives it the durations of the config, and `rooms.RegisterTimed(name, t, out, in)` its own: 0 is at once, and a negative one takes the config's. `rooms.Transitions()` lists the names and `rooms.DefaultTransition()` the default one.

### A shader

`room.Shader(e, key)` loads a post shader ([post-processing](post-processing.md#post-processing)) into the global scope. While the transition runs, the director appends two passes to `e.Post().Passes` and removes both at the end (don't replace `Passes` during a transition): a [`render.CopyPass`](post-processing.md#keeping-a-frame) that keeps the old room, then the shader's pass.

| Input | Value |
| --- | --- |
| `imageSrc0` | The frame: the old room until the swap, the new one after it |
| `imageSrc1` | The last frame of the old room |

Both include the passes the game has in `e.Post().Passes`, such as bloom or color grading, so the picture does not change when the transition takes over.

The copy runs in every frame until the swap and stops in the update right after it, before the new room is drawn (a tick is not a frame: Ebiten may run several ticks per draw). So a shader can cover the screen with the old room and take it away over the new one. The still costs one screen-sized image, declared in `e.Post().Targets` at the first transition and kept for the next ones.

The shader's `Params`:

| Uniform | Value |
| --- | --- |
| `Params.x` | Progress: 0 open, 1 covered |
| `Params.y`, `Params.z` | The first traveler on screen, in logical pixels (the screen centre without travelers) |
| `Params.w` | 0 while covering, 1 while uncovering |

An iris that closes on the hero:

```kage
//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	r := (1 - Params.x) * length(imageSrc0Size())
	d := distance(src-imageSrc0Origin(), Params.yz)
	return mix(c, vec4(0, 0, 0, 1), clamp(d-r+0.5, 0, 1))
}
```

```go
rooms.Register("iris", room.Shader(e, "global/fx/iris.kage"))
```

A dissolve that takes the old room away in grains over the new one:

```kage
//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	if Params.w == 0 {
		return imageSrc1At(src) // covering: hold the old room
	}
	n := fract(sin(dot(floor((src-imageSrc0Origin())/2), vec2(12.9898, 78.233))) * 43758.5453)
	if Params.x > n {
		return imageSrc1At(src) // this grain of the old room is still there
	}
	return imageSrc0At(src)
}
```

Wipes, pixelation and diamond tiles take the same uniforms and a different `Fragment`. A shader that is not loaded yet when a transition starts makes that one transition a black fade.

### A function

`room.Func(f)` calls `f` every tick with the `room.Frame`, and once more at the end with `Progress` 0 and `Phase` `room.Idle`, so `f` can undo what it changed:

```go
rooms.Register("zoom", room.Func(func(f *room.Frame) {
	f.Engine.Camera().Zoom = 2 + f.Progress*4
	f.Engine.Post().Fade = gfx.RGBA(0, 0, 0, uint8(255*f.Progress))
}))
```

### The interface

```go
type Transition interface {
	Begin(f *room.Frame)  // when the transition starts (in GoTo)
	Update(f *room.Frame) // every tick after that
	End(f *room.Frame)    // once the new room is uncovered
}
```

Use it when a transition needs setup and teardown, such as overlay entities:

```go
type curtains struct{ left, right ecs.Entity }

func (c *curtains) Begin(f *room.Frame)  { /* spawn two sprites with ScreenSpace */ }
func (c *curtains) Update(f *room.Frame) { /* move each across f.Progress of the screen */ }
func (c *curtains) End(f *room.Frame)    { /* delete them */ }

rooms.Register("curtains", &curtains{})
```

`room.Frame` holds `Engine`, `Phase`, `T` (the raw progress), `Progress` (`T` eased with `tween.InOutSine`), `Focus` (the first traveler on screen, in the old room during `Out` and in the new one during `In`), `From`, `To` and `Spawn`. One transition value runs one transition at a time.

The built-ins are `"fade"` (`room.Fade(gfx.Black)`, the default) and `"cut"` (`room.Cut()`, nothing drawn, with durations of 0, so the rooms swap at once). `room.Fade(color)` fades through another color through `render.PostChain.Fade`, which it resets to 0 at the end.

## Config

| Field | Default | Meaning |
| --- | --- | --- |
| `Spawn` | zero `tilemap.SpawnOptions` | The spawn options of the room with that id |
| `OnEnter` | none | Runs after each swap (also after `Start` and for a teleport), before the travelers are placed. It may set `CameraRig().Bounds` or any [camera setting](camera.md#settings), which the director then keeps (the world's blocks are applied before it runs). The same `room.Entered` value is sent as an event afterwards (`system.EventsOf[room.Entered]`), for systems such as music or a room name in the HUD |
| `OnLeave` | none | Runs when the travelers leave a room for another one; `room.Left` has `From`, `To`, the old `Room` and `Scrolled`, and is sent as an event too. The room may stay loaded ([open borders](#open-borders)). Not for `Start` or a teleport inside a room |
| `OnEnterWorld` | none | Runs when a world was entered, before its script's `Enter`. `room.WorldEntered` has `From`, `To`, `Room` and `Spawn`, and is sent as an event too |
| `OnLeaveWorld` | none | Runs before a world is left, with everything in it still there. `room.WorldLeft` has `From` and `To`, and is sent as an event too |
| `OnLoad` | none | Runs once for each room the director loads, after it spawned and before `OnEnter`. Use it to bring back what the room should remember |
| `OnUnload` | none | Runs right before the director unloads a room, with the travelers already taken out of its objects. Use it to save what the room should remember. Not when the game closes or `Scene` is popped |
| `OnError` | `log.Print` | Receives what goes wrong in a transition, in the loading of rooms and in the setup of open borders |
| `Default` | `"fade"` | The transition of exits and `GoTo` calls that name none |
| `Out`, `In` | 0.25 s | Cover and uncover times of transitions without their own; negative means none |
| `Slide` | 0.5 s | How long the view slides at a border with `"slide"`; negative means none |
| `EffectEase` | 0.5 s | How long the [layer effects](worlds.md#a-rooms-own-effects) take to change at an open border; negative means at once. At a slide they take as long as the slide |
| `KeepSimulating` | false | Leaves `StageSimulate` running during transitions and slides |
| `Scene` | nil | A `game.Scene`, not pushed yet, that gets the director instead of the root and loads the rooms ([scenes](engine.md#scenes)): popping or replacing it unloads the current room. Its rooms load once it is pushed |
| `NoExits` | false | Exits never fire (they keep their debug shapes) and every border is closed; `GoTo` still works. In an editor build it keeps Play inside the open room |


## From scripts

Scripts call the director through the `room` namespace: `room.GoTo`, `room.GoToWith`, `room.GoToWorld`, `room.RestartWorld`, `room.Forget`, `room.ForgetRoom`, `room.Room`, `room.World`, `room.Busy` and `room.JustEntered`, and reach its rooms with `room.Current`, `room.At`, `room.Of`, `room.Loaded` and `room.Scrolled` ([scripting](scripting.md#engine-namespaces)). A behavior hears of a change in `RoomEnter(self, from)` and `RoomLeave(self, to)` ([behaviors](scripting.md#behaviors)).

## Not covered

- A crossfade between the backgrounds of two connected rooms.
- Loading the next room's assets while the screen covers.
- Open borders between worlds, or on single sides of a room.
- Remembering what scripts or code spawned, changed tiles, or an object that moved to another room.
- Writing a save file from a script.
- An editor gizmo for exit areas beyond the debug shape, and pickers for `Target` and `Spawn`.
