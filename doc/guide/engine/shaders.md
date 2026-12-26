# Shaders

A sprite can be drawn through a [Kage](https://ebitengine.org/en/documents/shader.html) shader: a small program that runs once per pixel of the sprite and decides its color. Hit flashes, outlines, palette swaps, dissolves and "frozen" looks are a few lines each.

Shaders apply in four places: **per sprite**; **per layer group**, a range of layers drawn into an offscreen image that is composited through a shader (water, fog, desaturating the world) or with a blend mode (light maps); **post-processing**, a chain of passes over the whole finished frame (vignette, screen flash, color grading); and a **final pass** at window resolution (CRT scanlines).

Contents: [Quick start](#quick-start) · [How a sprite shader works](#how-a-sprite-shader-works) · [Examples](#examples) · [Driving Params](#driving-params) · [Time](#time) · [Tile layers](#tile-layers) · [Particles](#particles) · [Text, panels and shapes](#text-panels-and-shapes) · [A second image](#a-second-image) · [Layer groups](post-processing.md#layer-groups) · [Post-processing](post-processing.md#post-processing) · [Loading and errors](#loading-and-errors) · [Performance](#performance) · [Limits](#limits) · [API reference](#api-reference)

## Quick start

Three steps: write a `.kage` file, load it, and put the handle on a sprite.

`assets/fx/flash.kage`:

```kage
//kage:unit pixels

package main

// Params is Sprite.Params. x: how white the sprite is, 0..1.
var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	return mix(c, vec4(c.a), Params.x) * color
}
```

Go:

```go
// Hit makes an entity flash white and fade back.
type Hit struct {
	Left float32 // seconds of flash left
}

const flashTime = 0.15

// newFlashSystem turns Hit.Left into the shader's Params.x.
func newFlashSystem(w *ecs.World) game.System {
	hits := ecs.NewView2[Hit, gfx.Sprite](w)
	return func(ctx *game.Context) {
		dt := ctx.Time.Dt
		for _, c := range hits.Each() {
			hit, sp := c.Unpack()
			hit.Left = max(hit.Left-dt, 0)
			sp.Params[0] = hit.Left / flashTime
		}
	}
}

e := game.New(game.Config{FS: assets})
e.AddSystem(game.StageSimulate, "flash", newFlashSystem(e.World()))
e.Start(func(e *game.Engine) {
	sc := e.Assets().Global()
	flash := render.LoadShader(sc, "fx/flash.kage")
	hero := render.LoadSprite(sc, "chars/player.png")
	p := gfx.Vec2{X: 100, Y: 80}
	ecs.NewEntity3(e.World(),
		gfx.Transform{Pos: p},
		gfx.Sprite{ID: hero, Shader: flash},
		Hit{})
})
```

When the hero takes damage: `ecs.GetComp[Hit](w, hero).Left = flashTime`.

The shader handle stays on the sprite the whole time. With `Params.x` at 0 the shader draws the sprite unchanged, so "turning the effect on" is just writing a number. That never moves the entity between archetypes.

In a world or prefab file the same sprite is:

```json
"Sprite": { "ID": "chars/player.png", "Shader": "fx/flash.kage", "Params": [0, 0, 0, 0] }
```

`Shader` is an asset key (kind `shader`) and `Params` is optional: absent means four zeros.

## How a sprite shader works

The renderer draws the sprite's rectangle with your shader instead of copying the image. Position, rotation, scale, flips, pivot, interpolation and the blend mode are exactly as for an unshaded sprite. `Fragment` runs for every pixel of that rectangle and returns its color.

| Input | What it is |
| --- | --- |
| `src` (2nd argument) | Where this pixel is in the sprite's image, in **texture pixels**. Pass it to `imageSrc0At`. |
| `imageSrc0At(pos)` | The sprite image's color at `pos`, or transparent outside the sprite's frame (so neighbors of an edge pixel read as empty). |
| `imageSrc0Origin()`, `imageSrc0Size()` | Top-left corner and size of the sprite's frame inside its texture. `src - imageSrc0Origin()` is the position inside the frame, `(0,0)` at its top-left. |
| `color` (3rd argument) | `Sprite.Tint` (`Item.Color`) as a premultiplied color. **Multiply your result by it**, or tinting and fading stop working for this sprite. |
| `var Params vec4` | `Sprite.Params` (`Item.Params`). `Params.x` is `Params[0]`, and so on. Declare it only if you use it. |
| `var Time float` | The frame's time in seconds, the same for every shader in the frame (see [Time](#time)). Declare it only if you use it. |
| `dst` (1st argument) | The pixel's position on screen. Rarely needed. |

Rules:

- **Start every file with `//kage:unit pixels`.** Without it `src` is in texels and the examples here sample the wrong place.
- **Colors are premultiplied.** `imageSrc0At` returns `rgb` already multiplied by `a`, and so must your result: a half-transparent white is `vec4(0.5, 0.5, 0.5, 0.5)`, not `vec4(1, 1, 1, 0.5)`. Divide by `a` before comparing colors (see [palette swap](#palette-swap)).
- **`Params` must be `vec4` and `Time` must be `float`.** A shader that declares either with another type fails to load (see [errors](#loading-and-errors)).
- **No other uniforms are set.** You can declare others, but they stay zero. Put constants in the code.
- **Atlas frames work as is.** `imageSrc0` is the sprite's own frame, and `imageSrc0At` returns transparent outside it, so a shader cannot bleed into the neighboring frame.

## Examples

Each example is a complete `.kage` file. A test (`TestShaderGuideExamplesLoad` in `render`) loads every `kage` block on this page, so they all compile and pass the uniform check.

### Hit flash

The quick-start shader: blend towards white by `Params.x`. `vec4(c.a)` is premultiplied white with the pixel's own alpha, so transparent pixels stay transparent.

```kage
//kage:unit pixels

package main

// Params.x: 0 = normal, 1 = white.
// +shader:param:slot=x,label=Flash,min=0,max=1
var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	return mix(c, vec4(c.a), Params.x) * color
}
```

### Solid color (silhouette, team color)

Fill the sprite's shape with one color. Good for "behind a wall" silhouettes, a red damage flash or a team color.

```kage
//kage:unit pixels

package main

// Params.rgb: fill color. Params.a: amount, 0 = normal, 1 = solid fill.
var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	fill := vec4(Params.rgb, 1) * c.a
	return mix(c, fill, Params.a) * color
}
```

`Params: [4]float32{1, 0, 0, 0.6}` tints a sprite 60% towards solid red.

### Outline

Draw a one-pixel outline around the opaque part of the sprite: an empty pixel that has an opaque neighbor becomes the outline color.

```kage
//kage:unit pixels

package main

// Params.rgb: outline color. Params.a: 1 = show the outline, 0 = hide it.
var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	if c.a > 0 || Params.a == 0 {
		return c * color
	}
	n := imageSrc0At(src+vec2(1, 0)).a + imageSrc0At(src-vec2(1, 0)).a +
		imageSrc0At(src+vec2(0, 1)).a + imageSrc0At(src-vec2(0, 1)).a
	if n == 0 {
		return vec4(0)
	}
	return vec4(Params.rgb, 1) * Params.a * color
}
```

The shader can only paint inside the sprite's rectangle. The outline therefore needs at least one transparent pixel of padding around the art in the frame. Atlases trimmed by TexturePacker or Aseprite cut that padding away: export with a 1-pixel border ("extrude" or "border padding") for outlined sprites.

### Palette swap

Replace one color of the art by another, for example to give enemies different armor colors from one sprite sheet. The art uses a key color that never appears elsewhere.

```kage
//kage:unit pixels

package main

// Params.rgb: the color that replaces the key color.
var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	key := vec3(1, 0, 1) // magenta in the art
	c := imageSrc0At(src)
	if c.a > 0 && distance(c.rgb/c.a, key) < 0.1 {
		c = vec4(Params.rgb*c.a, c.a)
	}
	return c * color
}
```

`c.rgb/c.a` undoes the premultiplication before comparing, and `Params.rgb*c.a` redoes it. For several swaps, use several key colors and spread the targets over more sprites, or wait for texture palettes (a lookup texture), which need more inputs than `Params` offers.

### Dissolve

Make the sprite crumble away pixel by pixel as `Params.x` goes from 0 to 1, for deaths and teleports.

```kage
//kage:unit pixels

package main

// Params.x: 0 = whole sprite, 1 = gone.
var Params vec4

// hash returns a stable pseudo-random value in [0,1) for a pixel position.
func hash(p vec2) float {
	return fract(sin(dot(p, vec2(12.9898, 78.233))) * 43758.5453)
}

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	local := floor(src - imageSrc0Origin())
	if hash(local) < Params.x {
		return vec4(0)
	}
	return imageSrc0At(src) * color
}
```

The noise uses the position inside the frame (`src - imageSrc0Origin()`), not the texture position, so the pattern is the same for every frame of an animation and does not jump between frames.

### Desaturate (frozen, stunned, disabled)

Fade the sprite to gray. Combine it with a light blue `Tint` for a frozen look.

```kage
//kage:unit pixels

package main

// Params.x: 0 = full color, 1 = gray.
var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	g := dot(c.rgb, vec3(0.299, 0.587, 0.114))
	return mix(c, vec4(g, g, g, c.a), Params.x) * color
}
```

Because the colors are premultiplied, `g` already carries the pixel's alpha. No extra multiplication is needed.


## Driving Params

`Params` is plain data on the `Sprite` component, so anything that can change a component can drive an effect:

- **A Go system**, as in the [quick start](#quick-start): keep the effect's state (time left, target color) in your own component and write `Params` from it every tick.
- **World and prefab files** set initial values (`"Params": [1, 0, 0, 1]` for a red outline that is on from the start).

Patterns:

- **Keep the shader, animate `Params`.** One shader per effect family, with `Params` set to "off" values (usually zeros) when the effect is idle. Swapping `Sprite.Shader` also works and does not move the entity between archetypes either, but a fixed shader keeps sprites that share it batched (see [Performance](#performance)).
- **One effect per sprite.** A sprite has one shader. For a flash on an outlined sprite, write one shader that does both (`Params.x` flash, `Params.yzw` outline color) instead of stacking.
- **Let the shader read `Time` for looping motion.** Pulsing, wobbling and scrolling need no system at all: declare `var Time float` (see [Time](#time)). Keep `Params` for what game logic decides (on or off, strength, color, a per-sprite phase).

### Parameter markers

The doc comment of a uniform tells editors what each part of it means. For `var Params vec4` that lets the [particle editor](editor.md), the shader preview (`wpix-editor shaders/flash.kage`) and other editors show a labelled slider instead of four bare numbers. The game ignores the comments.

```text
// +shader:param:slot=x,label=Amount,min=0,max=1,default=0.5
// +shader:param:slot=yzw,label=Tint,default=#ff8000
```

| Key | Meaning |
| --- | --- |
| `slot` | `x`, `y`, `z`, `w` (or `r`, `g`, `b`, `a`), or a group of distinct letters such as `rgb`. |
| `label` | The control's name; quote it when it holds a space or a comma (`label="On, off"`). Defaults to the slot. |
| `min`, `max` | Bounds of a number, set together. |
| `default` | The value to start with, which the particle editor and the shader preview set when the shader is picked: a number, or `#rrggbb` / `#rrggbbaa` for a color. |
| `widget` | `color` (default for a group of 3 or 4 slots), `toggle` (a checkbox, one slot) or `angle` (degrees shown, radians stored, one slot). |

Each slot of a uniform belongs to one marker. Put the markers in the comment directly above a `var X T` declaration (or above `X` inside a `var ( ... )` group) whose type is `float`, `vec2`, `vec3` or `vec4`. A slot letter must exist in the type:

| Type | Slots |
| --- | --- |
| `float` | `x` |
| `vec2` | `x`, `y` |
| `vec3` | `x`, `y`, `z` |
| `vec4` | `x`, `y`, `z`, `w` |

A color group needs a `vec3` or `vec4`. `Time` takes no marker (the engine sets it). A declaration with several names (`var A, B vec4`), an array, a matrix or an inferred type cannot carry markers. A `+shader:param` anywhere else, such as in a function, above a constant, above `package` or in a loose comment, is an error.

The game feeds only `Params` (and `Time`), so the editors show the markers of `Params` only; the markers of other uniforms are read (`ParseAll`) and checked but not yet driven by any editor.

The editors read the markers with package `shaderparam`, which editors in other modules can use too (a game does not need it): `Parse` returns the `Params` markers, `ParseAll` those of every uniform, and `Defaults` the four numbers to start with. It reads the source as Go syntax, as Kage does. A source that does not parse returns that parse error and no parameters; a source without any `+shader:param` text is not parsed at all. Every other mistake is reported with its line number (`line 7: slot x is already used by the marker on line 3`), and the valid markers are still returned.

## Time

Every shader the renderer runs gets `var Time float`: sprite shaders, [layer group](post-processing.md#layer-groups) shaders, [post passes](post-processing.md#post-processing) and the final pass. A pulsing glow that needs nothing but the shader:

```kage
//kage:unit pixels

package main

// Params.x: glow strength, 0 = off. Params.y: phase in seconds, so sprites
// that share the shader do not pulse in lockstep.
var Params vec4

// Time is the frame's time in seconds.
var Time float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	pulse := 0.5 + 0.5*sin((Time+Params.y)*6)
	return mix(c, vec4(c.a), Params.x*pulse) * color
}
```

What `Time` is:

- **Simulation seconds.** With `game.Engine` it is the sum of the tick durations of every `Update` so far, interpolated between the last two ticks with the same alpha that interpolates positions. So it moves smoothly at any frame rate, and it stops whenever the game stops updating; it does not keep running in the background like a wall clock.
- **One value per frame.** Every shader of a frame sees the same `Time`, so it does not split Ebiten's batches (see [Performance](#performance)).
- **Without `game.Engine`** it is 0 until you call `renderer.SetTime(d)` (a `time.Duration`) before `Draw`. Use whatever clock your game has.
- **A `float32`.** It has about seven significant digits, so after a few hours of play it advances in steps of a millisecond or more and slow animations start to stutter. For long sessions wrap it in the shader: `mod(Time, 60)` with a period your effect repeats in.

Effects that start at an event (a flash on a hit, a dissolve on death) still belong in `Params`: a system writes the progress, because only the game knows when the event happened. Reading `Time` there would need the start time in `Params` anyway.

## Tile layers

A tile or image layer can draw through a shader, set on the [world's layer](worlds.md#layers) or from code:

| Layer field | Meaning |
| --- | --- |
| `shader` | The asset key of the `.kage` file. |
| `shaderParams` | An array of four numbers, all 0 when left out. |

`tilemap.Spawn` copies them into `TileLayer.Shader` and `TileLayer.Params`, which you can write at run time like `gfx.Sprite.Shader`.

- **Inputs.** The same as for sprites: the color argument is the layer tint, `Params` and `Time` are the uniforms. `imageSrc0` is a pre-rendered [chunk](tilemaps.md#chunk-pre-rendering) of 16x16 cells, or the tile itself in a layer with `"chunked": false` (and in one that [draws tile by tile by itself](tilemaps.md#chunk-pre-rendering)). The shader runs every frame either way, so `Time` animates it.
- **Chunk or tile.** Effects that read only the texel, `Time`, `Params` and the position `dst` look the same either way. An effect that uses the place inside the image (`imageSrc0Origin`, `imageSrc0Size`), such as a gradient over each tile, needs `"chunked": false`. Effects that sample neighbouring texels (distortion, outline) see the borders of the chunks or tiles: use the layer's `effect` for those, a [layer group](post-processing.md#layer-groups) that runs on the finished layer.
- **A bad shader does not fail the room.** The layer draws without it and the shader's own error is reported ([missing files](tilemaps.md#missing-tilesets-and-images)). `shaderParams` that are not four numbers are an error of the world document.
- **Cost.** One draw per visible chunk and per animated tile. Without chunks it is one per visible tile; Ebiten merges them into one GPU batch, but the CPU cost is one call per tile ([costs](tilemaps.md#costs)).

## Particles

A particle effect has `shader` and `params` keys, like a sprite has `Shader` and `Params` ([particles.md](particles.md#the-effect-file)). Every particle of the effect is drawn through the shader: `imageSrc0` is the particle sprite and the color argument is the particle's tint with its fades, so per-particle variation (a flicker that fades out) comes from the color, and `Params` are the same for all particles. In the `*.fx.json` file, `shader` is an asset key and `params` an optional array of 4 numbers.

A shaded particle is one draw call, so a shaded emitter costs CPU in proportion to its live particles instead of batching into a few quads. Keep shaded emitters small (`Max`) and put them on a layer of their own. A shader that is zero, loading or failed draws the particles normally.

## Text, panels and shapes

`gfx.Label`, `gfx.NineSlice` and `gfx.ParallaxPanel` have `Shader` and `Params` like a sprite. An outlined title, a glowing button frame or a dissolving dialog box use the same shaders as sprites:

```go
outline := render.LoadShader(sc, "fx/outline.kage")
ecs.NewEntity2(w, gfx.Transform{Pos: gfx.Vec2{X: 8, Y: 8}}, gfx.Label{
	Text: "GAME OVER", Font: font, Layer: 10,
	Shader: outline, Params: [4]float32{0, 0, 0, 1}, // black outline
})
```

In a room or prefab both fields are written like on `Sprite`: `"Shader": "fx/outline.kage"`, `"Params": [0, 0, 0, 1]`.

What the shader sees:

- **The whole item as one image.** The text (all its lines) or the panel at its `Size` is drawn first, white, at scale 1 and unrotated, into an offscreen image; the shader then runs over that image, which is placed, scaled, rotated and blended like a sprite. So `imageSrc0` is the whole text or panel, not one glyph or one panel piece: an outline runs around the outside of the text, a dissolve runs across the whole panel.
- **A margin of 4 pixels.** The image has a transparent border of 4 pixels on every side, so the [outline](#outline) and glow shaders have room to paint outside the item. Unlike sprites, nothing needs padding in the art. A parallax panel has the margin too, but nothing the shader paints there shows, because the panel is cropped at its frame.
- **The color argument** is `Label.Color`, `NineSlice.Tint` or `ParallaxPanel.Tint` (premultiplied), applied once to the whole item, as for a sprite's tint.

Custom extract systems get the same for `render.Item` of kind `KindText`, `KindNineSlice`, `KindRect`, `KindLine` and `KindCircle`, and for a panel queued with `Queue.PushPanel`: set `Item.Shader` and `Item.Params`. (`gfx.DebugShape` has no shader fields: debug drawing stays plain.)

**Cost.** Each shaded text, panel or shape is drawn on its own: the pending batch is flushed, the item is drawn into the offscreen image, and one shaded quad draws it. It never batches with its neighbours, so it costs a few draw calls where an unshaded one might cost none extra. That is fine for titles, damage numbers and dialog panels; do not shade hundreds of labels. An item larger than 4096 pixels (with the margin) in either direction, or one without area, draws without its shader. A shader that is zero, loading or failed draws the item normally.

## A second image

`gfx.Sprite.Aux` hands the shader a second image as `imageSrc1`: a noise texture for a dissolve that looks hand-drawn, a mask, a palette strip, a normal map. It is a sprite handle, so any image or atlas frame works, of any size. In a room or prefab it is an asset key like `ID`: `"Aux": "fx/noise.png"`.

```go
noise := render.LoadSprite(sc, "fx/noise.png")
ecs.NewEntity2(w, gfx.Transform{}, gfx.Sprite{
	ID: hero, Shader: dissolve, Aux: noise,
	Params: [4]float32{0.3}, // 30% gone
})
```

`imageSrc1At` does not take a position in the second image. Like every `imageSrcN` after the first, it takes **`imageSrc0Origin()` plus the position inside the second image**, and returns transparent outside it. So map the position in the sprite's frame to the second image first. To stretch the second image over the frame, whatever the two sizes:

```kage
//kage:unit pixels

package main

// Params.x: 0 = whole sprite, 1 = gone. imageSrc1 is a grayscale noise
// image; its red channel decides when each pixel goes.
var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	uv := (src - imageSrc0Origin()) / imageSrc0Size() // 0..1 inside the frame
	noise := imageSrc1At(imageSrc0Origin() + uv*imageSrc1Size())
	if noise.r < Params.x {
		return vec4(0)
	}
	return imageSrc0At(src) * color
}
```

To tile it at its own pixel size instead, use `mod(src - imageSrc0Origin(), imageSrc1Size())` as the position inside it.

- **Ignored without a shader.** `Aux` is only read through `Shader`.
- **No image is transparent.** The zero handle, and a sprite that is still loading or failed, give `imageSrc1At` transparent pixels, never the placeholder sprite.
- **Text, panels and shapes** take it through `render.Item.Aux` (custom extract systems); `gfx.Label`, `gfx.NineSlice` and `gfx.ParallaxPanel` have no `Aux` field.
- **Batching.** `Aux` is part of the batch key: shaded sprites with the same shader, frame, `Params`, blend and `Aux` image still share a draw call.

## Loading and errors

`render.LoadShader(sc, key)` loads a `.kage` file in the background, like every asset. Until it is ready the sprite draws **normally** (no shader), so nothing flickers or disappears while it loads.

| Problem | What happens |
| --- | --- |
| The file is missing | The asset fails; the sprite draws normally. |
| The Kage source does not compile | The asset fails with the compiler message; the sprite draws normally. |
| `Params` is declared with a type other than `vec4`, or `Time` with a type other than `float` | The asset fails with `shader uniforms: ... (want: var Params vec4, var Time float)`; the sprite draws normally. Without this check Ebiten would panic in the middle of drawing. |
| The shader handle is zero | No shader: the sprite draws normally. |

The error reaches `Config.OnAssetError` (by default it is logged) and `render.ShaderStoreOf(srv).Err(h)`. Use `render.LoadShaderSync` in tests and tools to load and get the error in one call.

## Hot reload

With [asset hot reload](assets.md#hot-reload) on (`Config.WatchInterval`, or a host calling `Assets().Changed`), saving a `.kage` file recompiles it and swaps the shader in place: the handle stays valid, and sprites, tile layers, particles, layer groups and post passes draw with the new shader on the next frame. A save that does not compile, or that declares `Params` or `Time` with the wrong type, keeps the previous shader drawing and reports `asset: reload failed, keeping previous version: <key>: <error>` once through `Config.OnAssetError`. In the [level editor](../../design/editor.md) the editor shows the same error.

`Params` that come from data follow too: a changed layer `shader` or `shaderParams` reaches the spawned [`TileLayer`](tilemaps.md) when its map reloads, unless game code wrote that field since `Spawn`. `Params` that game code sets (post passes, groups, systems) are code and do not reload.

## Performance

- **Drawing allocates nothing.** Shaded sprites, like unshaded ones, add no allocations per frame (`TestDrawShadedNoAllocs`).
- **Batching.** Consecutive shaded sprites with the same shader, the same **frame**, the same blend mode, **the same `Params`** and the same `Aux` image are one draw call ([rendering guide](rendering.md#batching)), so the particles of one effect cost about as much as unshaded ones. Each sprite with another frame or other `Params` is its own draw call and its own GPU batch: the shader sees its frame as `imageSrc0`, and Ebiten merges only draws with equal uniforms. The queue sorts sprites in a layer by shader, then by texture, so sprites that share both stay together. That is fine for the few sprites that are flashing or outlined at any moment. Avoid giving thousands of sprites individually different `Params` every frame, and make a shaded tile layer `Chunked` (every tile of a layer is another frame; a chunked layer runs the shader once per chunk).
- **Y-sorted layers** sort by Y first, so shaded and unshaded sprites interleave there and batch less.
- **Shaded text, panels and shapes** are a draw call of their own each, plus the draw into the offscreen image ([text, panels and shapes](#text-panels-and-shapes)). They allocate nothing of the engine's own (`TestDrawShadedKindsNoAllocs`).
- `Renderer.Stats().ShaderDraws` counts the draw calls that went through a shader in the last frame, `ShadedQuads` the items drawn through one.

## Limits

- `gfx.DebugShape` has no shader fields (`render.Item` shapes do).
- A sprite's shader paints only inside the sprite's rectangle: glows and outlines need transparent padding in the frame. Text and nine-slice panels get a 4 pixel margin instead.
- The per-sprite inputs are the `Params` vec4, the tint and one second image (`Aux`); for particles, the tint is the only per-particle input and there is no second image. `Time` is the same for all sprites.
- Layer groups cannot nest or overlap.
- Post targets are 8 bits per channel (Ebiten has no floating-point images), so colors cannot go above 1.0 and a bloom cannot tell bright from very bright; choose what glows with a [layer group](post-processing.md#bloom) instead. The final pass reads one image.

## API reference

| API | Package | What it does |
| --- | --- | --- |
| `gfx.Sprite.Shader` | `gfx` | `gfx.ShaderHandle`: the shader, zero for none. GOD: asset key, kind `shader`. |
| `gfx.Sprite.Params` | `gfx` | `[4]float32`: the shader's `Params` vec4. GOD: optional array of 4 numbers. |
| `gfx.Sprite.Aux` | `gfx` | `gfx.SpriteHandle`: the shader's second image, `imageSrc1` ([a second image](#a-second-image)). GOD: asset key, kind `sprite`, optional. |
| `gfx.Label.Shader`, `.Params`, `gfx.NineSlice.Shader`, `.Params`, `gfx.ParallaxPanel.Shader`, `.Params` | `gfx` | The same two fields on text and panels ([text, panels and shapes](#text-panels-and-shapes)). |
| `render.LoadShader(sc, key)` | `render` | Handle now, load in the background. `LoadShaderSync` blocks; `HoldShader` adds an owner. |
| `render.ShaderStore` | `render` | `Get` (nil `Shader` field = no shader), `Ready`, `Err`, `Key`, `Lookup`, `Generic`. From `ShaderStoreOf(srv)` or `StoresOf(srv).Shaders`. |
| `tilemap.TileLayer.Shader`, `.Params` | `tilemap` | The shader and `Params` of a tile or image layer; `Spawn` sets them from the layer's `shader` and `shaderParams`. |
| `shader`, `params` in `*.fx.json` | `particles` | The same two fields on a particle effect: asset key and optional array of 4 numbers. |
| `render.Item.Shader`, `Item.Params`, `Item.Aux` | `render` | The same fields on queue items of every drawn kind (sprite, canvas, text, nine-slice, parallax panel, rect, line, circle), for your own extract systems. |
| `render.ShaderUniformParams` | `render` | `"Params"`: the uniform's name. |
| `render.ShaderUniformTime` | `render` | `"Time"`: the name of the time uniform, a `float` in seconds. |
| `Renderer.SetTime(d)` | `render` | Sets `Time` for the following `Draw` and `DrawFinal`. `game.Engine` calls it every frame. |
| `Renderer.Stats().ShaderDraws`, `.ShadedQuads` | `render` | Shader draw calls and shaded items in the last `Draw`. |
| `render.GroupConfig` | `render` | Layer groups: `Add(GroupOptions) GroupID`, `Set`, `Options`, `Len`. `Renderer.SetGroups`; `game.Engine.Groups()`. |
| `render.GroupOptions` | `render` | `From`, `To`, `Shader`, `Params`, `Blend`, `Clear`, `SampleBelow`. |
| `render.Blend` | `render` | Blend modes of items and groups, `BlendNormal` to `BlendErase`: [kinds](kinds.md#blend-modes-renderblend). `BlendMultiply` multiplies onto what is below (light maps), `BlendErase` cuts holes in a group. |
| `Renderer.Stats().Groups` | `render` | Groups composited in the last `Draw`. |
| `render.PostChain` | `render` | `Passes []Pass` over the frame, `Final *Pass` at window resolution. `Renderer.SetPost`; `game.Engine.Post()` (also a world resource). |
| `render.Pass` | `render` | `Shader`, `Params`, `Off`, and the inputs and output: `Src`, `Extra`, `Out`. |
| `render.Target`, `PostChain.AddTarget` | `render` | An offscreen image for passes (`Scale` divides the screen size) and its declaration; returns a `TargetID`. |
| `render.TargetID` | `render` | `TargetChain`, `TargetFrame`, `TargetPrevious`, `TargetGroup(id)` or a declared target. |
| `PostChain.AddBloom(BloomOptions) Bloom` | `render` | Appends a bloom (three targets, five passes); `BloomOptions` has `Threshold`, `Strength`, `Radius` and `Src` (what glows). `Bloom.Set` retunes, `Bloom.SetOff` toggles it. |
| `Renderer.DrawFinal(screen, offscreen, geoM)` | `render` | The final pass, for `ebiten.FinalScreenDrawer`. `game.Engine` calls it. |
| `Renderer.Stats().PostPasses` | `render` | Post passes that ran, the final pass included. |

How it is built and why: [design/render-effects.md](../../design/render-effects.md#shaders).
