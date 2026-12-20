# Rooms and transitions

Package `room` moves the game between rooms. A room is a library level named by its base key (`"cave-1/cave-1"`, loaded with `LoadLevelBase`, see [asset-library.md](asset-library.md#engine)). You place exits and spawn points in the level editor; when the hero walks into an exit, the director covers the screen with a transition, swaps the rooms, puts the hero on the spawn point and uncovers the screen. Code can do the same with `GoTo`.

A room can also be a room of a native world (`forest.world.json`, loaded with `LoadRoom`, see [worlds.md](worlds.md)); then exits name rooms by id ([Rooms of native worlds](#rooms-of-native-worlds)).

Rooms are opt-in: `game` never imports `room`, and a game that does not call `room.Install` pays nothing.

- [Setup](#setup)
- [Exits, spawns and travelers](#exits-spawns-and-travelers)
- [Going to a room from code](#going-to-a-room-from-code)
- [What happens in a transition](#what-happens-in-a-transition)
- [Rooms of native worlds](#rooms-of-native-worlds)
- [Custom transitions](#custom-transitions)
- [Config](#config)
- [Not covered](#not-covered)

## Setup

Install the director once, before the first `Update`, and enter the first room:

```go
e := game.New(cfg)
rooms := room.Install(e, room.Config{
	// Spawn options for every room the director loads.
	Spawn: func(id string) tilemap.SpawnOptions {
		return tilemap.SpawnOptions{Chunked: true}
	},
	// Per-room setup after each swap, while the screen is still covered.
	OnEnter: func(ev room.Entered) {
		log.Printf("entered %s at %q", ev.To, ev.Spawn)
	},
})
rooms.Start("world-1/world-1", "start") // load the level world-1/world-1, no visual transition
```

The hero is a traveler:

```go
hero := ecs.NewEntity2(e.World(), gfx.Transform{}, room.Traveler{})
```

A game that loads its first room itself (a base level plus an extra GOD level, say) hands the levels to the director instead of calling `Start`. Leaving the room then unloads all of them:

```go
rooms.SetCurrent("world-1/world-1", worldLevel, objectsLevel)
```

## Exits, spawns and travelers

| Component | Fields | Meaning |
| --- | --- | --- |
| `RoomExit` | `Target`, `World`, `Spawn`, `Size`, `Trigger`, `Action`, `Transition` | An area that sends the travelers to the room `Target` (a base key, or a room id inside a [native world](#rooms-of-native-worlds); `""` is the current room), onto the spawn `Spawn`. `World` names another native world (`""`: the current one) |
| `SpawnPoint` | `Name` | An arrival point at the entity's `Transform.Pos` |
| `RoomTraveler` | none | Triggers exits, is moved to the spawn and survives the swap, with everything attached below it (`Parent`, such as the parts of its prefab) and the assets its components use. The hero is one |

An exit is an object with a `Transform` and a `RoomExit`, a spawn point one with a `Transform` and a `SpawnPoint` (the Room exit and Spawn point presets). In a level document:

```json
{ "id": "cave-door", "components": {
    "Transform": { "Pos": { "X": 560, "Y": 292 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
    "RoomExit": { "Target": "cave-1/cave-1", "Spawn": "cave-entry", "Size": { "X": 16, "Y": 16 },
                   "Trigger": 0, "Action": "", "Transition": "iris" } } },
{ "id": "from-cave", "components": {
    "Transform": { "Pos": { "X": 568, "Y": 330 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
    "SpawnPoint": { "Name": "from-cave" } } }
```

Like any object, an exit can carry more components: a `Sprite` for a visible door, a `ParticleEmitter` for a glow.

- **The area** is the rectangle from `Transform.Pos` (its top-left corner) with `Size`. Rotation and scale are ignored.
- **`Trigger` 0 (`room.OnEnter`)** fires when a traveler walks in: it is inside this tick and was outside before (`PrevPose().Pos`, the position at the start of the tick; a traveler created inside an exit has none, so it has not walked in). A traveler that arrives on a spawn inside an exit does not leave again at once; it has to walk out and back in.
- **`Trigger` 1 (`room.OnAction`)** fires when a traveler inside the area presses the input action named `Action` (a door that needs a button). The press is read from the traveler's `gfx.PlayerSlot` player, or player 0. An action the game did not declare goes to `OnError` once.
- **`Transition`** names a registered transition; `""` uses the default (`"fade"` unless `Config.Default` says otherwise). An unknown name uses the default and goes to `OnError` once.
- **Spawn lookup:** first a `SpawnPoint` with that name, then a Tiled object with that name in the room's maps, so a Tiled point such as `player` works too. A name that is found nowhere goes to `OnError` and leaves the travelers where they were.
- **Debug shapes:** the director gives every exit a `gfx.DebugShape` rectangle of its size and every spawn a small circle, so the debug overlay (`Engine.SetDebug`) shows them and the level editor can pick them. The shapes are runtime-only and never saved.

Exits and spawns are Game Objects in the level, not Tiled objects, because the editor validates and places them like everything else ([where to place objects](tiled.md#where-to-place-objects)). Exits drawn in Tiled still work with a few lines of game code:

```go
for l, o := range m.Tiled.ObjectsOfClass("exit") {
	min := tilemap.ObjectPos(l, o, lm.Pos)
	area := gfx.Rect{Min: min, Max: min.Add(gfx.Vec2{X: float32(o.Width), Y: float32(o.Height)})}
	if area.Contains(hero.Pos) && !area.Contains(hero.PrevPose().Pos) && !rooms.Busy() {
		target, _ := o.Props.String("target")
		spawn, _ := o.Props.String("spawn")
		rooms.GoTo(target, spawn)
	}
}
```

## Going to a room from code

```go
rooms.GoTo("cave-1", "from-world")                                    // the default transition
rooms.GoTo("boss", "arena", room.With("iris"), room.Seconds(0.6, 0.4)) // cover in 0.6 s, uncover in 0.4 s
rooms.GoTo("", "checkpoint-2")                                        // same room: a teleport behind a fade
```

`GoTo` returns false and does nothing while a transition runs (`rooms.Busy()`). `rooms.Room()` is the current room's id, `rooms.Current()` its levels and `rooms.Phase()` the running phase. `rooms.EnteredTick()` is the tick (`Engine.Tick()`) of the last swap, for code that polls instead of reading the `Entered` event. `Install` also sets the director as a World resource, so code that has only the World finds it with `ecs.GetResource[room.Rooms]` (scripts do). Problems found later (an unknown room, a room that fails to load, an unknown spawn) go to `Config.OnError` and leave the old room in place.

## What happens in a transition

| Phase | Progress | What the director does |
| --- | --- | --- |
| `Out` | 0 to 1 over the out time | Holds `StageSimulate` (`Engine.Hold`), so the hero cannot walk on |
| `Wait` | 1 | Loads the target level. Once it has spawned and its assets are done: calls `OnLeave`, holds the travelers' assets in the director's own scope, takes the travelers and what is attached to them out of the old room's levels, unloads those levels, sets `CameraRig().Bounds` to the new room's maps (for a world room the engine applied the room's [camera settings](worlds.md#camera) and bounds when it spawned), calls `OnEnter`, sends the `Entered` event, and waits for every level of the new room to spawn (also the ones `OnEnter` added with `SetCurrent`). Then it places the travelers on the spawn (`Transform.Teleport`), widens the bounds to levels `OnEnter` added (unless `OnEnter` set its own bounds, which stay) and snaps the camera |
| `In` | 1 to 0 over the in time | Releases the hold at the end |

- Loading starts only once the screen is covered, because the new room's map spawns at its own world position and could show through a half-covered old room. Both rooms are loaded only during `Wait`.
- Times are simulation time. The defaults are 0.25 s each way (`room.DefaultOut`, `room.DefaultIn`); `Start` uses the `"cut"` transition and no time.
- The input, camera and post stages keep running during a transition, so tweens advance and transitions can use them. `Config.KeepSimulating` keeps `StageSimulate` running too. The hold is engine-wide, so it holds the simulate systems of every scene, also of a menu pushed during the fade ([what runs when](engine.md#what-runs-when)).
- A scene that covers the director's scene (a pause menu with the default options) stops the director with it: the transition waits until the scene is popped.
- The director runs in `StagePost`. It does nothing but give exits and spawns their debug shapes while a `game.Tool` (the level editor) pauses the game. Transitions run on real time (`gfx.Time.Unscaled`), so the game's [time scale](engine.md#time) does not stretch them.

## Rooms of native worlds

In a [native world](worlds.md) a room is a room id of the world, not a base key:

```go
rooms.StartWorld("forest.world.json", "", "start")                // the world's default room, no transition
rooms.GoTo("loft", "from-start")                                   // a room of the current world
rooms.GoTo("hall", "entry", room.InWorld("caves.world.json"))      // a room of another world
rooms.GoTo("", "entry", room.InWorld("caves.world.json"))          // its default room
```

- **Which kind of id.** `GoTo` reads `id` as a room of the current world while the current room is a world room, as a room of the world `InWorld` names, and as a base key otherwise. An exit's `Target` follows the same rule, with `RoomExit.World` in place of `InWorld`. `""` in the current world is a teleport.
- **Loading.** The director loads the room with `LoadRoom` (`Config.Spawn(id)` gives its spawn options) and sets the camera bounds to the room's `position` plus `size`. The room's and the world's [camera blocks](worlds.md#camera) are applied by the engine when the room spawns, so they are on the rig before `OnEnter` runs. `rooms.World()` is the current world key (`""` for base-key rooms) and `Entered.World` the world entered.
- **Layers.** The new room installs its world's [layer table](worlds.md#the-layer-table) when it spawns, while the screen is covered, so Y-sort and band effects change behind the transition. Rooms of one world share the world's tilesets and packs.
- **Travelers across worlds.** A traveler's draw layers are numbers in the old world's bands. When the world changes, the director moves every drawn component of a traveler (and of the roots and absolute children attached to it) to the band with the same layer id in the new world, keeping the sublayer offset (`worldmap.MoveLayers`). A layer id the new world does not have goes to `OnError` and the component keeps its layer. Layers outside the world's bands (HUD) are left alone.
- **Errors.** An unknown room or world fails the transition like an unknown base key: `room: GoTo "<world>#<room>": ...` goes to `OnError` and the old room stays.

## Custom transitions

A transition must cover the whole screen at progress 1, because the swap happens then. There are three ways to write one.

### A shader

`room.Shader(e, key)` loads a post shader ([post-processing](post-processing.md#post-processing)) into the global scope. While the transition runs, the director appends a pass to `e.Post().Passes` and removes it at the end (don't replace `Passes` during a transition). The shader's `Params`:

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

Wipes, pixelation, dissolves and diamond tiles take the same uniforms and a different `Fragment`. A shader that is not loaded yet when a transition starts makes that one transition a black fade.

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

The built-ins are `"fade"` (`room.Fade(gfx.Black)`, the default) and `"cut"` (`room.Cut()`, nothing drawn). `room.Fade(color)` fades through another color through `render.PostChain.Fade`, which it resets to 0 at the end.

## Config

| Field | Default | Meaning |
| --- | --- | --- |
| `Spawn` | zero `tilemap.SpawnOptions` | The spawn options of the room with that id |
| `OnEnter` | none | Runs after each swap (also after `Start` and for a teleport), before the travelers are placed. It may add levels to the room with `SetCurrent`, and may set `CameraRig().Bounds` or any [camera setting](camera.md#settings), which the director then keeps (the world's blocks are applied before it runs). The same `room.Entered` value is sent as an event afterwards (`system.EventsOf[room.Entered]`), for systems such as music or a room name in the HUD |
| `OnLeave` | none | Runs when `GoTo` leaves a room for another one, before the old room's levels unload; `room.Left` has `From`, `To` and the old `Levels`. Use it to save what the room should remember. Not for `Start` or a teleport inside a room |
| `OnError` | `log.Print` | Receives what goes wrong in a transition |
| `Default` | `"fade"` | The transition of exits and `GoTo` calls that name none |
| `Out`, `In` | 0.25 s | Cover and uncover times; negative means none |
| `KeepSimulating` | false | Leaves `StageSimulate` running during transitions |
| `Scene` | nil | A `game.Scene`, not pushed yet, that gets the director instead of the root and loads the rooms ([scenes](engine.md#scenes)): popping or replacing it unloads the current room. Its rooms load once it is pushed |
| `NoExits` | false | Exits never fire (they keep their debug shapes); `GoTo` still works. Editor builds set it, so playing a level in the editor never unloads it |


## From scripts

Scripts call the director through the `room` namespace: `room.GoTo`, `room.GoToWith`, `room.GoToWorld`, `room.Room`, `room.World`, `room.Busy` and `room.JustEntered` ([scripting](scripting.md#engine-namespaces)).

## Not covered

- Slide or scroll transitions where both rooms are visible at once. Maps placed side by side in one Tiled `.world` already scroll with the camera.
- Loading the next room's assets while the screen covers.
- Saving room state (picked-up items) between visits: rooms load fresh. `OnLeave` is the place to save it yourself.
- An editor gizmo for exit areas beyond the debug shape, and pickers for `Target` and `Spawn`.
