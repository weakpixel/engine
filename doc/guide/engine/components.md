# Components (`gfx`)

Plain-data components. No Ebiten import, so they serialize and tools never compile a renderer. (`gfx` imports `ecs` only through its generated Game Object code.)

| Component | Space | Drawn by | Game Object |
| --- | --- | --- | --- |
| `Transform` | | all | yes |
| `Sprite` | world, or screen with `ScreenSpace` | `SpriteExtract` | yes |
| `Animator` | | `anim.AnimationSystem` | yes |
| `ParallaxPanel` | world, or screen with `ScreenSpace` | `ParallaxPanelExtract` | yes (preset Parallax panel) |
| `ScreenSpace` | | marks the object's `Sprite`, `NineSlice`, `ParallaxPanel`, `Label` and `ParticleEmitter` as fixed to the screen | yes |
| `Label` | world, or screen with `ScreenSpace` | `LabelExtract` | yes (preset Text) |
| `DebugShape` | world | `DebugExtract` | no |
| `SoundEmitter` | world (pans by `Transform`) | `sound.AudioSystem` (plays it) | yes (preset Sound) |
| `ParticleEmitter` | world, or screen with `ScreenSpace` | `particles.System` (simulates), `particles.Extract` (draws) | yes (preset Particles) |
| `PlayerSlot` | | game systems (read input) | yes |
| `UnscaledTime` | | `anim.AnimationSystem`, `particles.System` (keep real time) | yes |

```go
e := ecs.NewEntity2(w,
	gfx.Transform{Pos: gfx.Vec2{X: 100, Y: 50}},
	gfx.Sprite{ID: hero, Layer: 2, Origin: gfx.Vec2{X: 0.5, Y: 1}},
)
```

## Zero values draw normally

| Field | Zero means |
| --- | --- |
| `Transform.Scale` | `(1, 1)` |
| `Color` / `Sprite.Tint` / `Label.Color` | opaque white (no tint) |
| `Sprite.Origin` | the sprite's own default pivot (usually center). Written per frame by the `AnimationSystem` if the clip has a pivot |
| `Sprite.ID`, `Animator.Clip`, `Label.Font`, `SoundEmitter.Sound` | none: placeholder / untouched / silent |
| `Sprite.Shader` | no shader: the sprite draws normally |
| `Sprite.Aux` | no second image: the shader's `imageSrc1` is transparent |
| `SoundEmitter.Volume` | 1 (negative is silent) |
| `SoundEmitter.Bus` | `sound.BusSFX` |
| `ParticleEmitter` fields | zero values: see [particles.md](particles.md#the-component); the effect itself has defaults per key, see [the effect file](particles.md#the-effect-file) |
| `Animator.Speed` | 1 (negative also means 1) |
| `Camera.Zoom` | 1 |

Top-left pivot: use a tiny non-zero origin, `gfx.Vec2{X: 0.0001, Y: 0.0001}`.

## Transform

```go
gfx.Transform{Pos: p, Rot: 0, Scale: gfx.Vec2{X: 2, Y: 2}}
```

`Rot` is radians, clockwise on screen. `Prev` (a `gfx.Pose`: `Pos`, `Rot`, `Scale`, `Set`) is the pose at the start of the tick; the renderer blends its position to `Pos` ([interpolation](rendering.md#interpolation)). `extract.SnapshotTransforms` records it each tick (`Transform.Snapshot`). The zero `Prev` means "no previous pose", so a Transform created with only `Pos` set is drawn at `Pos` from its first frame, however it was created. It is runtime state, never in a file.

To place an entity somewhere without blending from where it was (a respawn, a door), call `Teleport`. Moving systems just assign `Pos`:

```go
t.Teleport(door) // Pos = door, Prev cleared: no streak across the screen
```

Scripts call the same method: `e.Transform.Teleport(door)`.

`PrevPose()` returns `Prev`, or the current pose when none is recorded (an entity created or teleported this tick). Systems that need the start-of-tick position (velocity from movement, entering an area) read `t.PrevPose().Pos`.

## Sprite

| Field | Meaning |
| --- | --- |
| `ID SpriteHandle` | the image (asset kind `sprite`) |
| `Layer int16` | draw order, higher on top |
| `Origin Vec2` | pivot as a fraction of the sprite size. A clip with a pivot (`*.anim.json`) owns it: the `AnimationSystem` overwrites it every tick |
| `FlipX`, `FlipY` | mirror |
| `Tint Color` | multiplies the image color |
| `Blend Blend` | how the sprite lands on what is below (`gfx.Blend`, the same values as `render.Blend`, see [kinds](kinds.md#blend-modes-renderblend)). Zero is normal. Give blended sprites a layer of their own so they batch |
| `Shader ShaderHandle` | draws the sprite through a Kage shader (asset kind `shader`); see [shaders](shaders.md) |
| `Params [4]float32` | the shader's `Params` vec4 uniform. Optional in GOD files (absent means zeros). Animate it rather than swapping shaders |
| `Aux SpriteHandle` | a second image for the shader, read as `imageSrc1` (asset kind `sprite`, optional); see [a second image](shaders.md#a-second-image) |
| `Hidden bool` | skip drawing. A field, not a tag, so toggling it does not move the entity between archetypes |

```go
sp := gfx.Sprite{ID: render.LoadSprite(sc, "ui/cursor.png")}
sp.Tint = gfx.RGBA(255, 120, 120, 255)
```

## ScreenSpace

A field-less tag that fixes an object to the screen (HUD, UI): its `Sprite`, `NineSlice`, `ParallaxPanel`, `Label` and `ParticleEmitter` are drawn in screen space, `Transform.Pos` is in logical screen pixels, the camera is ignored and nothing is culled. Worlds and prefabs write it as `"ScreenSpace": {}`; editors show it as the feature "Fixed to screen" and explain that position is in logical screen pixels.

A [room](worlds.md#objects) stores a tagged root's position directly in screen pixels. Moving the room keeps the HUD in place. Everything on a [screen layer](screen-layers.md) of the world gets the tag by itself.

```go
hud := ecs.NewEntity3(w, gfx.Transform{Pos: gfx.Vec2{X: 4, Y: 4}}, gfx.Sprite{ID: heart}, gfx.ScreenSpace{})
```

The extract systems select tagged entities with views of their own, so the tag costs nothing per entity. Adding or removing it moves the entity between archetypes: set it once, not every tick.

## NineSlice

A panel image that resizes without distorting its border. The image is cut by four insets into nine parts: the corners keep their pixel size, the edges stretch along one axis and the center stretches along both (or repeats, with `Tile`). One 24x24 panel then serves a dialog, a button and a health-bar frame.

| Field | Meaning |
| --- | --- |
| `ID SpriteHandle` | the image (asset kind `sprite`) |
| `Insets Insets` | `Left`, `Top`, `Right`, `Bottom` border widths in pixels of the image. All zero stretches the whole image |
| `Size Vec2` | the drawn size in pixels, before `Transform.Scale`. Zero (per axis) means the image's own size |
| `Layer int16` | draw order, as for `Sprite` |
| `Origin Vec2` | pivot as a fraction of `Size`. Zero is the top-left corner (not the sprite default) |
| `Tint Color`, `Blend Blend` | as for `Sprite` |
| `Tile bool` | repeat the edges and the center at the image's pixel size instead of stretching them; the last repeat in a row or column is cropped |
| `Hidden bool` | skip drawing |

`Transform.Scale` multiplies everything, corners included (pixel-art upscaling), and `Transform.Rot` rotates the panel around its origin. Insets larger than the image are clamped to it. When `Size` is smaller than the borders together, the borders shrink in proportion and the center is empty. Insets are measured on the frame as stored, so pack nine-slice art untrimmed.

A panel is one batch: its nine pieces come from one texture. Resize it by writing `Size`, which does not move the entity between archetypes.

```go
panel := render.LoadSprite(sc, "ui/panel.png")
box := ecs.NewEntity3(w, gfx.Transform{Pos: gfx.Vec2{X: 16, Y: 260}}, gfx.NineSlice{
	ID: panel, Insets: gfx.Insets{Left: 6, Top: 6, Right: 6, Bottom: 6}, Size: gfx.Vec2{X: 120, Y: 32}, Layer: 100,
}, gfx.ScreenSpace{})
// Later, e.g. a typewriter effect: just change the size.
ecs.GetComp[gfx.NineSlice](w, box).Size.X = 200
```

With [`ScreenSpace`](#screenspace) the panel is drawn in screen space and not culled. In a world, a `NineSlice` is culled with its size taken into account, so a panel whose pivot is off screen but whose body is visible is kept. An object with a `Transform` and a `NineSlice` places one in a room; the inspector shows `Insets` and `Size` as number fields and `ID` as a sprite asset field. `Shader` and `Params` draw the whole panel through a shader ([shaders guide](shaders.md#text-panels-and-shapes)).

## ParallaxPanel

A frame that shows up to four images behind each other, each with its own parallax and scrolling: the view through a window, a waterfall, or the sky of one room. The images never draw outside the frame, and a panel placed in a room is also cropped at the room's border.

| Field | Meaning |
| --- | --- |
| `Size Vec2` | the frame in pixels, before `Transform.Scale`. Zero (per axis) means the size of the first image that is set |
| `Origin Vec2` | pivot as a fraction of `Size`. Zero is the top-left corner |
| `Layer int16` | draw order, as for `Sprite` |
| `Tint Color` | multiplies the color of every image |
| `Shader`, `Params` | draw the whole panel through a [Kage shader](shaders.md#text-panels-and-shapes): ripples, haze, a soft edge |
| `Image1` to `Image4` | the images (asset kind `sprite`), from the back to the front. Empty ones are skipped |
| `Look1` to `Look4` | how each image is placed and moves, see below |
| `Hidden bool` | skip drawing; the images stand still meanwhile |

A `ParallaxLook` has these fields:

| Field | Meaning |
| --- | --- |
| `Parallax Vec2` | how far the image moves with the panel when the camera moves. `(1, 1)` is fixed to the panel, `(0, 0)` moves with the camera like something infinitely far away, and more than 1 is in front of the panel. A panel written in JSON starts at `(1, 1)`; one built in Go has to set it |
| `Scroll Vec2` | moves the image by itself, in panel pixels per second: positive X to the right, positive Y down. The image repeats along an axis it scrolls on |
| `Offset Vec2` | the image's top-left corner, in pixels from the panel's |
| `RepeatX`, `RepeatY bool` | repeat the image along the axis |
| `Tint Color` | multiplies this image's color |

```json
{ "id": "window", "layer": "back", "components": {
    "Transform": { "Pos": { "X": 200, "Y": 40 } },
    "ParallaxPanel": {
      "Size": { "X": 96, "Y": 64 },
      "Image1": "bg/sky.png", "Look1": { "Parallax": { "X": 0.2, "Y": 1 }, "RepeatX": true },
      "Image2": "bg/clouds.png", "Look2": { "Parallax": { "X": 0.4, "Y": 1 }, "Scroll": { "X": 12, "Y": 0 } } } } }
```

- **Parallax** is measured from the panel's center: while the camera is on it, every image sits at its `Offset`. An image with a parallax other than 1 moves off the frame as the camera goes away, so repeat it or make it larger than the frame.
- **The speed can change at any time**, for wind that picks up: `self.ParallaxPanel.Look2.Scroll.X = 60` in a script. The image goes on from where it is.
- **Images draw at their own pixel size.** `Transform.Scale` scales the frame together with the images. `Transform.Rot` and a negative scale are ignored.
- **The room's border.** The panel belongs to the room it is placed in, also as a child, and stays cropped to it when it moves. A panel that code or a script spawns, and one on a [traveler](rooms.md), has no such room and is cropped only at its frame.
- **Opacity.** The alpha of a `Tint` fades: the panel's fades each image, so the ones behind show through. With a `Shader` it fades the panel as one picture.
- **A shader** gets the whole frame as one picture, whatever part of it the camera or the room's border shows, and what it paints is cropped like the images.
- **With [`ScreenSpace`](#screenspace)** the images scroll but have no parallax, because the camera is ignored.

For one sky behind every room of a world, use an [image layer](worlds.md#layers) instead: it covers the whole view and goes on from room to room.

## Label

```go
font := render.LoadFont(sc, "fonts/ui.ttf#16")
ecs.NewEntity3(w, gfx.Transform{Pos: gfx.Vec2{X: 8, Y: 8}}, gfx.Label{Text: "Score: 0", Font: font, Layer: 10}, gfx.ScreenSpace{})
```

Drawn in the world, sorted by Y like a sprite, or in screen space with [`ScreenSpace`](#screenspace) (a HUD text like the score above). Labels are never culled. Text may allocate (Ebiten's layout). `Shader` and `Params` draw the text through a shader, for outlines and glows ([shaders guide](shaders.md#text-panels-and-shapes)).

## DebugShape

Collider and path visualization in world space. See [shape kinds](kinds.md#shape-kinds-gfxshapekind).

```go
gfx.DebugShape{Kind: gfx.ShapeCircle, Size: gfx.Vec2{X: 10}, Color: gfx.RGBA(0, 255, 0, 255)}
```

## Animator

```go
an := gfx.Animator{Clip: anim.LoadClip(sc, "chars/player.aseprite.json#run"), Speed: 1}
```

`Time`, `Frame`, `Done` are written by the system. Restart a clip: set `Clip`, zero `Time`, `Frame`, `Done`. See [animation.md](animation.md).

## UnscaledTime

```go
ecs.SetComp(w, cursor, gfx.UnscaledTime{})
```

A marker without fields: the entity's sprite clip and particles keep real time while the game's [time scale](engine.md#time) slows down or stops, for the animations of a pause menu.

## SoundEmitter

```go
em := gfx.SoundEmitter{Sound: sound.LoadSound(sc, "sfx/waterfall.ogg"), Loop: true, Volume: 0.6}
```

One-shot (`Loop` off) plays once and sets `Done`, and keeps playing if the entity dies; a looping emitter plays while the entity has it. `Voice` and `Done` are written by the system. See [audio.md](audio.md#soundemitter).

## ParticleEmitter

```go
fx := particles.LoadEffect(sc, "global/fx/sparks.fx.json")
p := gfx.ParticleEmitter{Effect: fx, Layer: 5}
```

Plays a particle effect (a `*.fx.json` asset) at the entity: spawns, moves and fades particles; the particles are pool entries, not entities. See [particles.md](particles.md).

## PlayerSlot

`gfx.PlayerSlot{Player: 1}` says which input player controls the entity: the index for `Router.Player`. A game's controller system reads that player's action state for every entity with the component, so one system drives every player's character. Worlds and prefabs set it under the key `PlayerSlot`. See [input.md](input.md#the-controller-pattern).

## Collision components

Package `collision` has `Collider`: a rect, circle or anim-body shape with its categories and the categories it reacts to. See [collision.md](collision.md#collider).

## Room components

Package `camera` has `CameraTarget` (`camera.Target` in Go, [the target](camera.md#target)) and `CameraZone` (`camera.Zone`, [zones](camera.md#camera-zones)).

Package `room` has its own components (`room.Exit`, `room.Spawn`, `room.Traveler` in Go): `RoomExit`, `SpawnPoint`, `Remember` and the tag `RoomTraveler`. See [rooms.md](rooms.md#exits-spawns-and-travelers).

## Speech components

Package `speech` has `SpeechVoice` (`speech.Speaker` in Go) (an entity that speaks with `Say`) and `DialogueBox` (an entity that plays a dialogue file); the Talker and Dialogue box presets place them. See [speech.md](speech.md).

## Value types

```go
v := gfx.Vec2{X: 1, Y: 2}
v.Add(o); v.Sub(o); v.Mul(2); v.Lerp(o, 0.5)

r := gfx.Rect{Min: gfx.Vec2{}, Max: gfx.Vec2{X: 10, Y: 10}}
r.Contains(v)      // Min inclusive, Max exclusive
r.Grow(4)          // negative shrinks

c := gfx.RGBA(255, 0, 0, 255)   // packed 0xRRGGBBAA, non-premultiplied
gfx.White; gfx.Black
red, g, b, a := c.Floats()      // [0,1]; the zero Color returns opaque white
```

A fully transparent color is any value with alpha 0 but other bits set, e.g. `gfx.RGBA(255, 255, 255, 0)`.
In files a `Color` is the string `"#rrggbbaa"` (`"#rrggbb"` is opaque); `gfx.ParseColor` reads it and `c.String()` writes it, see [Colors](../god/game-object-definition.md#colors).

## Boxes

Hit and hurt boxes of animation frames (from an `*.anim.json`, see [animation.md](animation.md#animation-definition-animjson)). Plain data, not components.

```go
b := gfx.Box{Kind: gfx.BoxHit, ID: "slash", Rect: gfx.IRect{X: -17, Y: -2, W: 35, H: 17}} // relative to the pivot, pixels
r := b.World(&transform, sprite.FlipX, sprite.FlipY) // gfx.Rect in world units; rotation ignored
```

`IRect{X, Y, W, H int32}` is an integer rect (top-left, y down). `BoxKind` is `BoxHurt` or `BoxHit` ([kinds](kinds.md#box-kinds-gfxboxkind)). `World` mirrors around the pivot for flips (`x' = -(x + w)`), honors `Transform.Scale` (zero means 1) and does not allocate.

## Handles

`gfx.SpriteHandle`, `gfx.FontHandle`, `gfx.ClipHandle`, `gfx.ShaderHandle`, `gfx.SoundHandle` and `gfx.MusicHandle` are the handle types components hold: 8-byte, comparable and pointer-free. The zero value means "none". Load them with `render.LoadSprite`, `render.LoadFont`, `anim.LoadClip`, `render.LoadShader`, `sound.LoadSound` and `sound.LoadMusic`; see [Game-facing handles](assets.md#game-facing-handles).
