# Goscript API reference

> Generated from goscript built-ins and script API source. Do not edit this page directly. Update the source and run `go generate ./goscript` to regenerate it.

This page lists built-in functions, the `list` and `dict` collection forms, and engine namespace calls available to `.gs` scripts.

The `number` label means either `int` or `float`; it is not a script type. Other runtime APIs, including `world`, `res`, `comp`, `input`, `log`, `tween`, `vec2`, `rgba`, the methods of `Vec2` and `Rect`, and collision queries, are documented in the [scripting guide](scripting.md). The language syntax and value rules are described in the [goscript design reference](../../design/goscript.md#the-language).

## Built-in functions

### `len`

Returns the byte length of a string or the number of items in a list or dict. A nil list or dict has length zero.

```text
len(value) int
```

### `int`

Converts an int or float to int. Float conversion truncates toward zero and errors when the value is outside the int64 range.

```text
int(value) int
```

### `float`

Converts an int or float to float.

```text
float(value) float
```

### `min`

Returns the smallest of one or more int or float values. The result is an int when every argument is an int, and a float otherwise.

```text
min(value, values...) number
```

### `max`

Returns the largest of one or more int or float values. The result is an int when every argument is an int, and a float otherwise.

```text
max(value, values...) number
```

### `abs`

Returns the absolute value of an int or float. The result keeps the input kind.

```text
abs(value) number
```

### `print`

Writes the values separated by spaces and a newline to the script output.

```text
print(values...)
```

### `append`

Appends values to a list and returns that list. Appending to nil creates a list.

```text
append(list, values...) list
```

### `delete`

Removes key from a dict. Deleting a missing key or from a nil dict does nothing.

```text
delete(dict, key)
```

### `string`

Returns a string unchanged or formats another value using its script representation.

```text
string(value) string
```

### `panic`

Stops the current script call with a runtime error containing the formatted value.

```text
panic(value)
```

### `maybe`

Reads a chain of fields and indexes and returns nil when any step before the last is nil, instead of failing: a missing dict entry, an absent component, a nil field. Wrong types, indexes out of range and stale entities still fail.

```text
maybe(x.a.b[k].c) any
```

## The `list` type

Write a list literal as `list{...}`. Lists can hold values of different kinds. Use an integer index to read or replace an item, `append` to add items, and `len` to get the item count. A `range` loop gives each item's index and value. A slice such as `items[1:3]` creates a list containing the selected items.

```goscript
items := list{"one", 2}
items[1] = 3
items = append(items, "four")
for i, item := range items {
	print(i, item)
}
```

## The `dict` type

Write a dictionary literal as `dict{key: value, ...}`. Read or set an item with `values[key]`; a missing key returns `nil`. Use `value, ok := values[key]` when you need to tell whether a key is present, and `delete(values, key)` to remove one. A key that is an identifier also reads and writes like a field, `values.red`; assigning through such a path creates the dictionaries missing on the way, and `maybe(values.a.b)` gives nil instead of failing when a step is missing. A `range` loop gives each key and value. Nil and NaN cannot be dictionary keys.

```goscript
scores := dict{"red": 2, "blue": 1}
scores["red"]++
score, ok := scores["green"]
if !ok {
	score = 0
}
delete(scores, "blue")
for key, value := range scores {
	print(key, value)
}
print(score)
```

## `anim` namespace

### `anim.Done`

anim.Done reports whether e's non-looping clip reached its last frame.

```text
anim.Done(e Entity) bool
```

### `anim.Frame`

anim.Frame returns the index of e's current frame in its clip.

```text
anim.Frame(e Entity) int
```

### `anim.Play`

anim.Play plays clip on e's Animator. It restarts only when the clip changes, so calling it every tick with the same clip keeps it playing.

```text
anim.Play(e Entity, clip Clip)
```

### `anim.Restart`

anim.Restart plays e's clip from its start.

```text
anim.Restart(e Entity)
```

## `camera` namespace

### `camera.AddTrauma`

camera.AddTrauma adds t to the camera shake (0..1).

```text
camera.AddTrauma(t float)
```

### `camera.Follow`

camera.Follow makes the camera follow e: at the end of the stage, e gets a camera.Target and every other entity loses its one. A dead e only removes the others'.

```text
camera.Follow(e Entity)
```

### `camera.Pos`

camera.Pos returns the world position at the center of the view.

```text
camera.Pos() Vec2
```

### `camera.ResetFollow`

camera.ResetFollow takes back everything SetFollow set.

```text
camera.ResetFollow()
```

### `camera.SetBounds`

camera.SetBounds keeps the view inside b; the zero rectangle is unbounded.

```text
camera.SetBounds(b Rect)
```

### `camera.SetZoom`

camera.SetZoom sets the zoom; 0 means 1.

```text
camera.SetZoom(z float)
```

### `camera.Snap`

camera.Snap makes the camera jump to its goal on the next tick instead of moving there.

```text
camera.Snap()
```

### `camera.View`

camera.View returns the rectangle of the world the camera shows: ViewSize around Pos.

```text
camera.View() Rect
```

### `camera.ViewSize`

camera.ViewSize returns the width and height of the world the camera shows, in world units: it follows the zoom and the size of the game's screen. A rotation does not count.

```text
camera.ViewSize() Vec2
```

### `camera.Zone`

camera.Zone returns the camera zone the camera is in, an entity with a CameraZone, or nil. It is the zone of the camera's last move, so during Simulate the one of the tick before.

```text
camera.Zone() Entity
```

### `camera.Zoom`

camera.Zoom returns the zoom, world units to pixels.

```text
camera.Zoom() float
```

## `collision` namespace

### `collision.Category`

collision.Category returns the category called name, as colliders and tile layers name it; combine several with |. A name nothing else uses is a new category.

```text
collision.Category(name string) int
```

### `collision.Raycast`

collision.Raycast casts a ray from from to to against the colliders and solid tiles of one of categories, as the last collision run placed them, and returns the first hit: the entity (nil for a tile), the point, the normal and true; or nil, two zero vectors and false.

```text
collision.Raycast(from Vec2, to Vec2, categories int) (Entity, Vec2, Vec2, bool)
```

## `debug` namespace

### `debug.Circle`

debug.Circle draws the outline of the circle of radius r around center, like Line.

```text
debug.Circle(center Vec2, r float, c Color)
```

### `debug.Enabled`

debug.Enabled reports whether the debug overlay is on, so a script can skip work that only feeds debug drawing.

```text
debug.Enabled() bool
```

### `debug.Line`

debug.Line draws a line from a to b in this tick's frame while the debug overlay is on; it does nothing while it is off.

```text
debug.Line(a Vec2, b Vec2, c Color)
```

### `debug.Rect`

debug.Rect draws the outline of r, like Line.

```text
debug.Rect(r Rect, c Color)
```

## `math` namespace

### `math.Abs`

math.Abs returns the absolute value of x.

```text
math.Abs(x float) float
```

### `math.Atan2`

math.Atan2 returns the angle of the point x, y in radians, from -Pi to Pi.

```text
math.Atan2(y float, x float) float
```

### `math.Ceil`

math.Ceil returns the smallest whole number not below x.

```text
math.Ceil(x float) float
```

### `math.Clamp`

math.Clamp returns x limited to lo..hi.

```text
math.Clamp(x float, lo float, hi float) float
```

### `math.Cos`

math.Cos returns the cosine of x (radians).

```text
math.Cos(x float) float
```

### `math.Deg`

math.Deg converts radians to degrees.

```text
math.Deg(rad float) float
```

### `math.EaseInBack`

math.EaseInBack eases t in 0..1 with a back curve that starts slow.

```text
math.EaseInBack(t float) float
```

### `math.EaseInBounce`

math.EaseInBounce eases t in 0..1 with a bounce curve that starts slow.

```text
math.EaseInBounce(t float) float
```

### `math.EaseInCubic`

math.EaseInCubic eases t in 0..1 with a cubic curve that starts slow.

```text
math.EaseInCubic(t float) float
```

### `math.EaseInElastic`

math.EaseInElastic eases t in 0..1 with a elastic curve that starts slow.

```text
math.EaseInElastic(t float) float
```

### `math.EaseInExpo`

math.EaseInExpo eases t in 0..1 with a expo curve that starts slow.

```text
math.EaseInExpo(t float) float
```

### `math.EaseInOutBack`

math.EaseInOutBack eases t in 0..1 with a back curve that starts and ends slow.

```text
math.EaseInOutBack(t float) float
```

### `math.EaseInOutCubic`

math.EaseInOutCubic eases t in 0..1 with a cubic curve that starts and ends slow.

```text
math.EaseInOutCubic(t float) float
```

### `math.EaseInOutExpo`

math.EaseInOutExpo eases t in 0..1 with a expo curve that starts and ends slow.

```text
math.EaseInOutExpo(t float) float
```

### `math.EaseInOutQuad`

math.EaseInOutQuad eases t in 0..1 with a quad curve that starts and ends slow.

```text
math.EaseInOutQuad(t float) float
```

### `math.EaseInOutSine`

math.EaseInOutSine eases t in 0..1 with a sine curve that starts and ends slow.

```text
math.EaseInOutSine(t float) float
```

### `math.EaseInQuad`

math.EaseInQuad eases t in 0..1 with a quad curve that starts slow.

```text
math.EaseInQuad(t float) float
```

### `math.EaseInSine`

math.EaseInSine eases t in 0..1 with a sine curve that starts slow.

```text
math.EaseInSine(t float) float
```

### `math.EaseLinear`

math.EaseLinear returns t unchanged: no easing.

```text
math.EaseLinear(t float) float
```

### `math.EaseOutBack`

math.EaseOutBack eases t in 0..1 with a back curve that ends slow.

```text
math.EaseOutBack(t float) float
```

### `math.EaseOutBounce`

math.EaseOutBounce eases t in 0..1 with a bounce curve that ends slow.

```text
math.EaseOutBounce(t float) float
```

### `math.EaseOutCubic`

math.EaseOutCubic eases t in 0..1 with a cubic curve that ends slow.

```text
math.EaseOutCubic(t float) float
```

### `math.EaseOutElastic`

math.EaseOutElastic eases t in 0..1 with a elastic curve that ends slow.

```text
math.EaseOutElastic(t float) float
```

### `math.EaseOutExpo`

math.EaseOutExpo eases t in 0..1 with a expo curve that ends slow.

```text
math.EaseOutExpo(t float) float
```

### `math.EaseOutQuad`

math.EaseOutQuad eases t in 0..1 with a quad curve that ends slow.

```text
math.EaseOutQuad(t float) float
```

### `math.EaseOutSine`

math.EaseOutSine eases t in 0..1 with a sine curve that ends slow.

```text
math.EaseOutSine(t float) float
```

### `math.Floor`

math.Floor returns the largest whole number not above x.

```text
math.Floor(x float) float
```

### `math.FromAngle`

math.FromAngle returns the unit vector at angle a (radians).

```text
math.FromAngle(a float) Vec2
```

### `math.InvLerp`

math.InvLerp returns where v lies between a and b, 0 at a and 1 at b (0 when a == b).

```text
math.InvLerp(a float, b float, v float) float
```

### `math.Lerp`

math.Lerp returns a + (b-a)\*t.

```text
math.Lerp(a float, b float, t float) float
```

### `math.LerpVec`

math.LerpVec returns a + (b-a)\*t for vectors.

```text
math.LerpVec(a Vec2, b Vec2, t float) Vec2
```

### `math.Max`

math.Max returns the larger of a and b.

```text
math.Max(a float, b float) float
```

### `math.Min`

math.Min returns the smaller of a and b.

```text
math.Min(a float, b float) float
```

### `math.Pow`

math.Pow returns x to the power y.

```text
math.Pow(x float, y float) float
```

### `math.Rad`

math.Rad converts degrees to radians.

```text
math.Rad(deg float) float
```

### `math.Rand`

math.Rand returns a random float in 0..1 (1 excluded).

```text
math.Rand() float
```

### `math.RandInt`

math.RandInt returns a random int in lo..hi, both included; lo when hi is below lo.

```text
math.RandInt(lo int, hi int) int
```

### `math.RandRange`

math.RandRange returns a random float in lo..hi (hi excluded).

```text
math.RandRange(lo float, hi float) float
```

### `math.Round`

math.Round returns x rounded to the nearest whole number, halves away from zero.

```text
math.Round(x float) float
```

### `math.Seed`

math.Seed restarts the random numbers with seed, so a run can repeat.

```text
math.Seed(seed int)
```

### `math.Sign`

math.Sign returns -1, 0 or 1.

```text
math.Sign(x float) float
```

### `math.Sin`

math.Sin returns the sine of x (radians).

```text
math.Sin(x float) float
```

### `math.Sqrt`

math.Sqrt returns the square root of x.

```text
math.Sqrt(x float) float
```

## `particles` namespace

### `particles.Play`

particles.Play spawns a one-shot emitter of effect at pos and returns it: an entity with a Transform and a ParticleEmitter with DespawnOnDone, owned by the calling system's scene like world.Spawn. It exists at the end of the stage and deletes itself once its particles are done.

```text
particles.Play(effect Effect, pos Vec2) Entity
```

### `particles.Restart`

particles.Restart starts e's effect over: Time and Done are zeroed and Stop cleared.

```text
particles.Restart(e Entity)
```

### `particles.Stop`

particles.Stop stops e's emitter from spawning; live particles finish their life.

```text
particles.Stop(e Entity)
```

## `physics` namespace

### `physics.Gravity`

physics.Gravity returns the world gravity, in world units per second squared. It is what pulls a PhysicsBody with a GravityScale of 1.

```text
physics.Gravity() Vec2
```

### `physics.MoveAndSlide`

physics.MoveAndSlide moves e by delta against the solids its collider detects, uses its Mover settings, writes Contacts if it has one, and returns how far it moved.

```text
physics.MoveAndSlide(e Entity, delta Vec2) Vec2
```

### `physics.SetGravity`

physics.SetGravity sets the world gravity from the next physics step on, until it is set again; rooms and worlds do not change it.

```text
physics.SetGravity(g Vec2)
```

## `prefab` namespace

### `prefab.Load`

prefab.Load returns the prefab p, which a key loads: prefab.Load(key) starts loading a prefab whose key is built at run time.

```text
prefab.Load(p Prefab) Prefab
```

### `prefab.Ready`

prefab.Ready reports whether the prefab p is loaded and can spawn.

```text
prefab.Ready(p Prefab) bool
```

### `prefab.Spawn`

prefab.Spawn queues spawning the prefab p with overrides (component values that replace or add the root's) and returns the root entity, which exists at the end of the stage and belongs to the calling system's scene, like world.Spawn. It fails for a prefab that is not ready: a constant key is loaded before the script starts, a key built at run time loads on first use (check prefab.Ready).

```text
prefab.Spawn(p Prefab, overrides ...any) Entity
```

### `prefab.SpawnOnLayer`

prefab.SpawnOnLayer is Spawn onto the layer whose render layers begin at base: prefab.SpawnOnLayer(hud, room.Layer("status")). The Layer of the prefab's objects is their order within that layer. On a layer of the world that is fixed to the screen, every object of the prefab is too, and its position is in screen pixels.

```text
prefab.SpawnOnLayer(p Prefab, base int, overrides ...any) Entity
```

## `rect` namespace

### `rect.Centered`

rect.Centered returns the rectangle of size around c.

```text
rect.Centered(c Vec2, size Vec2) Rect
```

### `rect.XYWH`

rect.XYWH returns the rectangle with corner (x, y) and size (w, h).

```text
rect.XYWH(x float, y float, w float, h float) Rect
```

## `room` namespace

### `room.Busy`

room.Busy reports whether a transition runs.

```text
room.Busy() bool
```

### `room.Forget`

room.Forget makes every room forget what its objects with a Remember component were like, for a new game. The rooms that are loaded do not save their state until they load again.

```text
room.Forget()
```

### `room.ForgetRoom`

room.ForgetRoom is Forget for the room id of the current world.

```text
room.ForgetRoom(id string)
```

### `room.GoTo`

room.GoTo starts the default transition to room id, placing travelers on the spawn point named spawn. It returns false when a transition is already running.

```text
room.GoTo(id string, spawn string) bool
```

### `room.GoToWith`

room.GoToWith is GoTo with the transition named transition ("" for the default) and the seconds of covering and uncovering (zero is instant; both negative keep the transition's own durations, one negative is zero).

```text
room.GoToWith(id string, spawn string, transition string, out float, in float) bool
```

### `room.GoToWorld`

room.GoToWorld starts the default transition to room id of the world document world ("caves.world.json"; id "" is its default room), placing travelers on the spawn point named spawn. Another world than the current one starts empty: everything of the old one is deleted, the hero too, and the new world's script or its default room brings a hero. Scenes above the rooms' scene, such as a pause menu, close. It returns false when a transition is already running.

```text
room.GoToWorld(world string, id string, spawn string) bool
```

### `room.JustEntered`

room.JustEntered reports whether a room was entered in this tick or the previous one. A script in StageSimulate sees it once, in the tick after the swap.

```text
room.JustEntered() bool
```

### `room.Layer`

room.Layer returns the first of the 100 render layers of the layer id of the current world, for an object a script spawns: ParticleEmitter{Layer: room.Layer("lights")}. Add 1 to 99 to order objects within it. Look it up when you spawn, because another world has its layers in other places. An unknown layer, or no world, is an error.

```text
room.Layer(id string) int
```

### `room.LayerClear`

room.LayerClear returns the color SetLayerClear sets: the world's, also in a room that shows its own. The errors are SetLayerParam's.

```text
room.LayerClear(id string) Color
```

### `room.LayerGlow`

room.LayerGlow returns the strength SetLayerGlow sets: the world's, also in a room that shows its own. The errors are SetLayerParam's.

```text
room.LayerGlow(id string) float
```

### `room.LayerParam`

room.LayerParam returns number i (0 to 3) of the Params SetLayerParam sets, to ease from the value it has: the world's, also in a room that shows its own. The errors are SetLayerParam's.

```text
room.LayerParam(id string, i int) float
```

### `room.LayerVisible`

room.LayerVisible reports whether the game shows the layer id of the current world; false for an unknown layer or no world.

```text
room.LayerVisible(id string) bool
```

### `room.OwnLayerClear`

room.OwnLayerClear returns the color the active room shows. The errors are SetOwnLayerParam's.

```text
room.OwnLayerClear(id string) Color
```

### `room.OwnLayerGlow`

room.OwnLayerGlow returns the strength of the glow the active room shows, to ease from it. The errors are SetOwnLayerParam's.

```text
room.OwnLayerGlow(id string) float
```

### `room.OwnLayerParam`

room.OwnLayerParam returns number i (0 to 3) of the Params the active room shows, to ease from it with SetOwnLayerParam. The errors are SetOwnLayerParam's.

```text
room.OwnLayerParam(id string, i int) float
```

### `room.ResetLayer`

room.ResetLayer takes back what the game changed on a layer: its visibility and its effect are the world file's again, in the active room too. An unknown layer, or no world, is an error.

```text
room.ResetLayer(id string)
```

### `room.RestartWorld`

room.RestartWorld leaves the current world and enters it again, as if the game came from another one: everything in it is deleted, the world's script runs its Leave and its Enter, and the travelers arrive in room id ("" is the default room) on the spawn point named spawn. Variables of script libraries keep their values. It returns false when a transition is already running, and before the first world.

```text
room.RestartWorld(id string, spawn string) bool
```

### `room.Room`

room.Room returns the id of the current room, "" before the first.

```text
room.Room() string
```

### `room.Scrolled`

room.Scrolled reports whether the hero came into the current room across an open border, without a transition.

```text
room.Scrolled() bool
```

### `room.SetLayerClear`

room.SetLayerClear sets the color a layer with an effect starts from in every frame, such as the ambient light of a light map; a zero alpha is transparent. It is the world's value as SetLayerParam's is, with the same errors.

```text
room.SetLayerClear(id string, c Color)
```

### `room.SetLayerGlow`

room.SetLayerGlow sets the strength of the glow of a layer with an effect; 0 is none. An effect without a glow in the world file glows with the default threshold and radius. It is the world's value as SetLayerParam's is, with the same errors.

```text
room.SetLayerGlow(id string, strength float)
```

### `room.SetLayerParam`

room.SetLayerParam sets number i of the Params the shader of a layer's effect reads: 0 is Params.x, 3 is Params.w. It is the world's value: it stays while the world does, across its rooms, and starts from the world file again with another world. A room with Params of its own for the layer keeps showing those. An unknown layer, a layer without an effect, or no world, is an error.

```text
room.SetLayerParam(id string, i int, v float)
```

### `room.SetLayerVisible`

room.SetLayerVisible shows or hides the layer id of the current world (Engine.SetWorldLayerVisible): its tiles and objects alike. The world file's "visible" is the start value. An unknown layer, or no world, is an error.

```text
room.SetLayerVisible(id string, on bool)
```

### `room.SetOwnLayerClear`

room.SetOwnLayerClear sets the color a layer starts from in every frame, for the active room only; a zero alpha is transparent. It lasts as long as SetOwnLayerParam's change, with the same errors.

```text
room.SetOwnLayerClear(id string, c Color)
```

### `room.SetOwnLayerGlow`

room.SetOwnLayerGlow sets the strength of the glow of a layer for the active room only; 0 is none. It lasts as long as SetOwnLayerParam's change, with the same errors.

```text
room.SetOwnLayerGlow(id string, strength float)
```

### `room.SetOwnLayerParam`

room.SetOwnLayerParam sets number i of the Params the shader of a layer's effect reads (0 is Params.x, 3 is Params.w) for the active room only, such as a storm that grows in one room. The effect may be the room's own or the world's. The change is gone when another room becomes the active one; SetLayerParam changes the world's value instead. An unknown layer, a layer without an effect in the room, or no world, is an error.

```text
room.SetOwnLayerParam(id string, i int, v float)
```

### `room.World`

room.World returns the world key of the current room, "" before the first.

```text
room.World() string
```

## `scene` namespace

### `scene.Layer`

scene.Layer returns the render layer PushOnLayer or ReplaceOnLayer opened the scene of the running script on, to put what the scene spawns there: prefab.SpawnOnLayer(menu, scene.Layer()). It is an error in a scene that was opened without a layer.

```text
scene.Layer() int
```

### `scene.Name`

scene.Name returns the name of the scene whose system runs the script.

```text
scene.Name() string
```

### `scene.Pop`

scene.Pop queues popping the top scene. It fails when only the root is on the stack (a push queued in the same tick does not count).

```text
scene.Pop()
```

### `scene.Push`

scene.Push queues pushing the scene added under name. The change applies at the start of the next Update.

```text
scene.Push(name string)
```

### `scene.PushOnLayer`

scene.PushOnLayer is Push for a scene that draws from a render layer on, such as a menu on a screen layer of the current world: scene.PushOnLayer("pause", room.Layer("menus")). Without DrawBelow in the scene's options, nothing on lower layers is drawn while it is open.

```text
scene.PushOnLayer(name string, layer int)
```

### `scene.Replace`

scene.Replace queues replacing the top scene with the scene added under name.

```text
scene.Replace(name string)
```

### `scene.ReplaceOnLayer`

scene.ReplaceOnLayer is Replace for a scene that draws from a render layer on, as PushOnLayer does.

```text
scene.ReplaceOnLayer(name string, layer int)
```

### `scene.Top`

scene.Top returns the name of the top scene of the stack ("root" when nothing was pushed).

```text
scene.Top() string
```

## `screen` namespace

### `screen.PostOn`

screen.PostOn reports whether a post effect is switched on.

```text
screen.PostOn(name string) bool
```

### `screen.PostParam`

screen.PostParam returns the number SetPostParam sets, to ease from the one it has.

```text
screen.PostParam(name string, i int) float
```

### `screen.SetPost`

screen.SetPost switches a post effect on or off: one of "post" in game.json, such as the scanlines a menu lets the player turn off. It lasts until it is called again. An unknown effect is an error, as in every function here.

```text
screen.SetPost(name string, on bool)
```

### `screen.SetPostParam`

screen.SetPostParam sets number i of a post effect: of the Params of its shader (0 is Params.x, 3 is Params.w), or of a bloom the threshold (0), the strength (1) or the radius (2). It lasts until it is set again.

```text
screen.SetPostParam(name string, i int, v float)
```

## `sound` namespace

### `sound.Play`

sound.Play plays s once on the effects bus: sound.Play("sfx/jump.wav"). A sound that is not loaded (yet) plays nothing, like every request of the sound queue.

```text
sound.Play(s Sound)
```

### `sound.PlayAt`

sound.PlayAt plays s once at the world position at, panned and attenuated by the listener.

```text
sound.PlayAt(s Sound, at Vec2)
```

### `sound.PlayMusic`

sound.PlayMusic switches the music to track, crossfading over fade seconds.

```text
sound.PlayMusic(track Music, fade float)
```

### `sound.SetVolume`

sound.SetVolume sets the volume of the bus named bus: "sfx", "music", "ui", "voice", or "bus4" to "bus7" for the game's own buses.

```text
sound.SetVolume(bus string, v float)
```

### `sound.StopMusic`

sound.StopMusic fades the music out over fade seconds.

```text
sound.StopMusic(fade float)
```

### `sound.Volume`

sound.Volume returns the volume of the bus named bus.

```text
sound.Volume(bus string) float
```

## `speech` namespace

### `speech.Next`

speech.Next advances box's dialogue: it completes the running line or goes on to the next one (the game's "advance" input).

```text
speech.Next(box Entity)
```

### `speech.Pause`

speech.Pause pauses e's line.

```text
speech.Pause(e Entity)
```

### `speech.PauseDialogue`

speech.PauseDialogue pauses box's dialogue.

```text
speech.PauseDialogue(box Entity)
```

### `speech.Play`

speech.Play plays the dialogue of the DialogueBox box from line start.

```text
speech.Play(box Entity, start int)
```

### `speech.Playing`

speech.Playing reports whether box plays a dialogue.

```text
speech.Playing(box Entity) bool
```

### `speech.Resume`

speech.Resume resumes e's paused line.

```text
speech.Resume(e Entity)
```

### `speech.ResumeDialogue`

speech.ResumeDialogue resumes box's paused dialogue.

```text
speech.ResumeDialogue(box Entity)
```

### `speech.Revealed`

speech.Revealed returns how many bytes of e's line are shown.

```text
speech.Revealed(e Entity) int
```

### `speech.Say`

speech.Say speaks text with e's voice, replacing a line e is saying.

```text
speech.Say(e Entity, text string)
```

### `speech.SayAs`

speech.SayAs uses voice instead of e's own, so e does not need a voice of its own.

```text
speech.SayAs(e Entity, text string, voice Voice)
```

### `speech.SayWith`

speech.SayWith is Say with a speed factor (0 means 1) and instant, which shows the whole text at once.

```text
speech.SayWith(e Entity, text string, speed float, instant bool)
```

### `speech.Skip`

speech.Skip ends e's line at once, all text shown.

```text
speech.Skip(e Entity)
```

### `speech.Speaking`

speech.Speaking reports whether e is saying a line.

```text
speech.Speaking(e Entity) bool
```

### `speech.Stop`

speech.Stop ends e's line where it is.

```text
speech.Stop(e Entity)
```

### `speech.StopDialogue`

speech.StopDialogue stops box's dialogue.

```text
speech.StopDialogue(box Entity)
```

## `time` namespace

### `time.Freeze`

time.Freeze stops time for seconds of real time, at least one tick, and lets it go on by itself at the scale it had. During a freeze another one only counts if it lasts longer than the rest of the first.

```text
time.Freeze(seconds float)
```

### `time.Scale`

time.Scale returns the game's time scale: 1 is normal speed.

```text
time.Scale() float
```

### `time.SetScale`

time.SetScale sets the game's time scale from the next tick on, until it is set again: 1 is normal speed, 0.5 slow motion, 0 stops time.

```text
time.SetScale(s float)
```

### `time.UnscaledDt`

time.UnscaledDt returns the length of a tick in seconds of real time, for what must go on in slow motion or a freeze.

```text
time.UnscaledDt() float
```

