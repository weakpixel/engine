# Layer groups and post-processing

Shaders that work on more than one sprite: a layer group draws a range of layers into an offscreen image and composites it through a shader, and post-processing runs full-screen passes over the finished frame. Writing a shader, `Params`, `Time` and the sprite examples are in the [shaders guide](shaders.md).

## Layer groups

A layer group draws a range of render layers into an offscreen image instead of the screen. When the last item of the group is drawn, the image is composited onto what is below it: through a shader, with a blend mode, or both. Use it when an effect belongs to a layer, not to a sprite: water that ripples the scene behind it, a light map that darkens everything except around torches, the world turning gray while the game is paused.

```go
groups := e.Groups() // *render.GroupConfig; render.NewRenderer users call r.SetGroups(groups)
water := groups.Add(render.GroupOptions{
	From: 2, To: 2, // layers 2..2, inclusive
	Shader: render.LoadShader(e.Assets().NewScope("fx"), "fx/water.kage"),
	SampleBelow: true, // the shader gets the scene below as imageSrc1
})
```

| `GroupOptions` field | Meaning |
| --- | --- |
| `From`, `To` | The layers of the group, inclusive. Groups may not share a layer. |
| `Shader`, `Params` | Composites the group image. Zero, loading or failed: the image is composited unchanged. |
| `Blend` | How the result lands on what is below: any `render.Blend` ([kinds](kinds.md#blend-modes-renderblend)); `BlendMultiply` for light maps. |
| `Clear` | The color the image starts from every frame. Zero is transparent. A visible `Clear` composites even when no item is in the group, unless all its layers are [hidden](rendering.md#hidden-layers). |
| `ShadeEmpty` | Run `Shader` also when no item is in the group: for a shader that draws something itself, such as fog, or bends what is below. Without it the effect is gone while its layers are empty. A group whose layers are all hidden never runs it. The effects of [world layers](worlds.md#layers) have it on, those of [screen layers](screen-layers.md) off. |
| `SampleBelow` | Copy the screen below the group and pass it to the shader as `imageSrc1`. One screen-sized copy per frame. |
| `Glow` | The bright parts of the group's image shine over what is below and beside them; layers in front cover the glow. `Threshold`, `Strength` (0: no glow) and `Radius`, as in [bloom](#bloom), but without defaults. It is made of the image as it is before `Shader`, and added right after the composite. |
| `NoComposite` | Draw the group's layers into its image and never composite it, not even an empty group with a visible `Clear`. `Shader`, `Params`, `Blend`, `SampleBelow` and `Glow` are ignored and the group is not counted in `Stats().Groups`. Only [post passes that read it](#layers-as-pass-inputs) see the image. |
| `Off` | Draw the group's layers as if there were no group, without a draw call of its own. The group keeps its id and its layers, so an effect can come and go; a pass that reads it gets an empty image. |

Layers outside every group draw straight to the screen, as before. Layers above a group draw on top of its result.

`groups.Remove(id)` removes a group between frames; the other ids stay valid, `Add` may hand the id out again, and the renderer frees the group's image at its next `Draw`. `groups.Free(from, to)` reports whether no group uses a layer of the range, so a range that comes from data (a [world's band effects](worlds.md#layers)) can be checked before `Add`. `Len()` counts the groups that are not removed.

| Panic | When |
| --- | --- |
| `render: group From > To` | `Add` or `Set` with an empty range |
| `render: group layers overlap` | `Add` or `Set` with a range that shares a layer with another group |
| `render: unknown group` | `Set`, `Options` or `Remove` with an id `Add` did not return, or that was removed |

The groups of a world's layer effects belong to the world: change them through [`Engine.SetWorldLayerParam` and its siblings](worlds.md#layers) or `room.SetLayerParam`. Those of [screen layers](screen-layers.md) belong to the engine: `Engine.SetScreenLayerParam` or `screen.SetLayerParam`. `Clear` is premultiplied; `render.ClearColor` converts a `gfx.Color`.

### Group shaders

A group shader is a Kage shader like a sprite shader, but it runs once per **screen** pixel:

- `imageSrc0At(src)` is the group image at that pixel (logical screen size, `src` in pixels, same as the screen position).
- `imageSrc1At(src)` is the scene below the group, with `SampleBelow`. Without it, it is transparent.
- `Params` is the group's `Params`. There is no tint; `color` is white.
- `Time` is the frame's [time](shaders.md#time) in seconds, as for sprite shaders.

Water: ripple the scene behind the water layer and tint it with the water sprites (Params.x is the ripple height in pixels):

```kage
//kage:unit pixels

package main

var Params vec4

var Time float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	water := imageSrc0At(src)
	if water.a == 0 {
		return vec4(0) // no water here: keep the scene as it is
	}
	wave := sin(src.y/6 + Time*3) * Params.x
	behind := imageSrc1At(src + vec2(wave, 0))
	return behind*(1-water.a) + water // water over the rippled scene
}
```

Because the shader replaces the group's pixels with the scene plus water, it only works with `SampleBelow`. Pixels it returns transparent leave the screen as it was.

Gray world while paused: a group over all world layers (UI layers stay above it), with the desaturate shader from the [examples](shaders.md#desaturate-frozen-stunned-disabled) adapted to read the group image:

```kage
//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	g := dot(c.rgb, vec3(0.299, 0.587, 0.114))
	return mix(c, vec4(g, g, g, c.a), Params.x)
}
```


### Light maps

A light map needs no shader. Clear a group to the ambient light color, draw lights into it additively, and multiply the result onto the scene:

```go
const lightLayer = 10 // above the world, below the UI
groups.Add(render.GroupOptions{
	From: lightLayer, To: lightLayer,
	Clear: color.RGBA{R: 40, G: 40, B: 70, A: 255}, // night: dark blue
	Blend: render.BlendMultiply,
})
// Each torch: a soft white (or warm) radial sprite on lightLayer, BlendAdditive.
```

Where no light is, the scene is multiplied by the ambient color; under a light it gets brighter, up to unchanged at full white. A [particle effect](particles.md) with additive emitters is a light too: put its `ParticleEmitter` on the light layer. Because `Clear` is visible, the darkness applies even on frames without any light sprite.

### Fog of war and flashlights

`BlendErase` cuts holes by the source's alpha. Clear a group to the fog color, draw soft white sprites into it with `BlendErase`, and composite the group normally:

```go
const fogLayer = 10
groups.Add(render.GroupOptions{
	From: fogLayer, To: fogLayer,
	Clear: color.RGBA{A: 230}, // dark fog, almost opaque
})
// Each viewer: a radial gradient sprite on fogLayer with Blend: gfx.BlendErase.
```

Where an eraser sprite is opaque the fog is gone; its soft edge fades the fog back in. Erase only makes sense inside a group, on the screen it erases to the window background.

### Animating a group

`Set` replaces a group's options between frames. Changing `Params`, `Shader`, `Blend` or `Clear` allocates nothing, so a system can do it every tick. A game system reaches it as `ctx.Engine.Groups()` (also a world resource):

```go
func WaterSystem(ctx *game.Context) {
	groups := ctx.Engine.Groups()
	o := groups.Options(water)
	o.Params[0] = 2 // ripple height; the ripples move with the built-in Time
	if ecs.GetResource[Weather](ctx.World).Storm {
		o.Params[0] = 6
	}
	groups.Set(water, o)
}
```

### Costs

Each group in use is one more screen-sized image, one clear and one composite draw per frame; `SampleBelow` adds a copy, and `Glow` five shader draws, into a half-size and two quarter-size images that all groups share. `Renderer.Stats().Groups` counts the groups composited in the last frame. Drawing with groups allocates nothing (`TestDrawGroupsNoAllocs`).

## Post-processing

A post chain runs full-screen shaders over the finished frame: everything `Draw` drew, layer groups included, plus the background the engine filled before. Each pass reads the output of the one before it; the last one writes the screen.

```go
fx := e.Assets().NewScope("fx")
post := e.Post() // *render.PostChain; render.NewRenderer users call r.SetPost(post)
post.Passes = []render.Pass{
	{Shader: render.LoadShader(fx, "fx/flash.kage")},                               // 0: screen flash
	{Shader: render.LoadShader(fx, "fx/vignette.kage"), Params: [4]float32{0.7}},   // 1: vignette
}
post.Final = &render.Pass{Shader: render.LoadShader(fx, "fx/crt.kage"), Params: [4]float32{0.35}}
```

| `Pass` field | Meaning |
| --- | --- |
| `Shader` | Runs once per pixel of the frame. Zero, loading or failed: the pass is skipped. |
| `Params` | The shader's `Params` vec4. |
| `Off` | Skips the pass without removing it (a settings toggle). |

`PostChain.Fade` (a `gfx.Color`) covers the frame with a color after the passes and before `Final`, without a shader: its alpha says how much, and, unlike a sprite tint, a zero alpha byte (the zero value) means no fade. `post.Fade = gfx.RGBA(0, 0, 0, 128)` darkens the frame by half; a fade costs one draw while it is on. Room transitions fade through it ([rooms.md](rooms.md#custom-transitions)).

A post shader works like a [group shader](#group-shaders): `imageSrc0At(src)` is the frame so far, at logical resolution, `src` in pixels. Its result replaces the pixel, alpha included, so return an opaque color unless you want the window to show through.

With no pass that runs (no passes, all `Off`, shaders still loading) the renderer draws straight to the screen as if there were no chain, and allocates nothing.

### Targets and multiple inputs

A pass can read up to four images and write either the chain or an offscreen **target**, and targets can be smaller than the screen. That is what effects like bloom and multi-scale blur need: shrink the frame, blur the small copy, add it back. Passes that set none of the fields below work as described above.

```go
post := e.Post()
half := post.AddTarget(render.Target{Scale: 2}) // half the screen size
half2 := post.AddTarget(render.Target{Scale: 2})
// down, blur and add are shader handles loaded with render.LoadShader.
post.Passes = []render.Pass{
	{Shader: down, Out: half},                       // frame -> half-size copy
	{Shader: blur, Src: half, Out: half2},           // blurred into another target
	{Shader: add, Extra: [3]render.TargetID{half2}}, // chain + half2 -> chain
}
```

| `Target` field | Meaning |
| --- | --- |
| `Scale` | Divides the screen size: 1 (or 0) is the screen size, 2 half, 4 a quarter, rounded up. The image follows screen resizes, is allocated the first frame a running pass uses it, and starts transparent. |

`post.AddTarget(t)` appends a target and returns its `render.TargetID`. Declare targets before the first frame that uses them and keep their order: passes name them by ID.

| `TargetID` | Meaning |
| --- | --- |
| `render.TargetChain` (0) | The chain so far. As `Src`: the output of the pass before (the frame for the first one). As `Out`: the next chain image, or the screen for the last pass that writes it. As an `Extra` entry, zero means unused. |
| `render.TargetFrame` | The frame `Draw` produced, before any pass. Input only. |
| `render.TargetPrevious` | What the chain showed on the previous frame (the current frame on the first frame and after a resize). Input only. |
| `render.TargetGroup(id)` | The image of layer group `id`: its items drawn over its `Clear`, before its shader and blend, at the screen size. Input only. See [Layers as pass inputs](#layers-as-pass-inputs). |
| any `AddTarget` result | That target. |

| `Pass` field | Meaning |
| --- | --- |
| `Src` | The image read as `imageSrc0`. Zero: the chain. |
| `Extra` | The images read as `imageSrc1` to `imageSrc3`. Zero: unused. |
| `Out` | The image written. Zero: the chain. A pass that writes a target leaves the chain as it was. |

If no running pass writes the chain, the frame reaches the screen unchanged. A skipped pass (`Off`, shader not loaded) writes nothing: its `Out` keeps what it held last frame, or is transparent if it was never written.

**Coordinates.** A pass draws one quad over its `Out` image, and `src` spans all of `Src`, in `Src`'s pixels. A pass that writes a quarter-size target from the full frame runs once per quarter pixel, and `src` is the corner shared by the 2x2 or 4x4 block of frame pixels it covers; sample the pixel centers around it to average them. Kage takes the position of `imageSrc1At` and the following in `imageSrc0`'s texture, so map `src` to the other image's pixels and add `imageSrc0Origin()`:

```kage
//kage:unit pixels

package main

// Adds imageSrc1 (Extra[0]), whatever its size, to imageSrc0 (Src).
func Fragment(dst vec4, src vec2, color vec4) vec4 {
	rel := (src - imageSrc0Origin()) / imageSrc0Size() * imageSrc1Size() // in imageSrc1's pixels
	return imageSrc0At(src) + imageSrc1At(imageSrc0Origin()+rel)
}
```

`imageSrcNAt` samples the nearest pixel, so a small image read at full size shows blocks. Sample four neighbours and `mix` them for a bilinear upsample; the bloom's `add` shader does.

A pass may not read the image it writes, and only the chain and targets can be written. These panic when `Draw` finds them in a running pass (skipped passes are not checked):

| Problem | Panic |
| --- | --- |
| `Src`, an `Extra` entry or `Out` is not a special value, a declared target or an existing group | `render: unknown post target <id> in pass <i>` |
| `Out` is also read by the pass | `render: post pass <i> reads and writes target <id>` |
| `Out` is `TargetFrame` or `TargetPrevious` | `render: post pass <i> writes TargetFrame` (or `TargetPrevious`) |
| `Out` is a `TargetGroup` | `render: post pass <i> writes group <g>` |

### Effects by name

`Config.Post` lists effects over the finished picture, screen layers included, that a menu or a script switches by name. A [script game](script-games.md) sets the same list as [`post` in `game.json`](game-config.md#post-effects).

```go
e := game.New(game.Config{
	Post: []game.PostEffect{
		{Name: "bloom", Bloom: &render.BloomOptions{Threshold: 0.8, Strength: 0.6}},
		{Name: "crt", Shader: "global/fx/crt.kage", Params: [4]float32{0.35}, Final: true},
	},
})
e.SetPost("crt", false)          // a settings menu turns it off
e.SetPostParam("bloom", 1, 1.2)  // the strength of the bloom
```

They run in the order of the list, before the passes of your own in `e.Post().Passes`. They are a chain of their own, `e.Post().Before`, which belongs to the engine: change them with the calls below, never through it.

| Script | Go | Does |
| --- | --- | --- |
| `screen.SetPost(name, on)`, `PostOn(name)` | `e.SetPost(name, on)`, `PostOn(name)` | Switch an effect, and tell whether it is on |
| `screen.SetPostParam(name, i, v)`, `PostParam(name, i)` | `e.SetPostParam(name, i, v)`, `PostParam(name, i)` | Set and read number `i` of the shader's `Params`; of a bloom 0 is the threshold, 1 the strength and 2 the radius |
| | `e.HasPost(name)` | Whether the list has the effect |
| | `e.ResetPost()` | All of them as in the list again |
| | `e.PostEffects()` | A copy of the list, without what `SetPost` and `SetPostParam` changed |

A change lasts until the next one, across rooms and scenes. The calls that set or read one effect allocate nothing. In the [level editor](editor.md) the effects are off in edit mode, unless the host shows them, and on in Play.

| Panic | When |
| --- | --- |
| `game: Config.Post: ...` | `New` with an effect without a name or listed twice, with neither or both of `Shader` and `Bloom`, with a `Shader` that is not an asset key, or with a `Final` that is a bloom or not the last one |
| `game: <Method>: unknown post effect "<name>"` | A method of the table with a name the list does not have |
| `game: <Method>: param <i> is not in 0..3` | `SetPostParam`, `PostParam` |

### Changing the effects while the game runs

A running engine takes another list, for an editor or a settings file that is read again. The world, the scenes, a running transition and what you added to `e.Post()` are not touched.

```go
list := e.PostEffects()
list[0].Bloom.Strength = 1.2
err := e.UpdatePost(list) // values: at once
if errors.Is(err, game.ErrPostStructure) {
	err = e.ReconfigurePost(list) // anything: at the start of an Update
}
```

| Go | Takes | Takes effect |
| --- | --- | --- |
| `e.UpdatePost(list)` | A list that differs only in values: `Params`, `Off`, the numbers of a bloom. Any other list is `game.ErrPostStructure` | In the next frame. It allocates nothing, so a slider can call it in every tick |
| `e.ReconfigurePost(list)` | Every valid list: effects added, removed or reordered, another shader, a bloom in place of a shader, another final effect | As a whole at the start of an `Update`, before any system, once its new shaders are loaded or failed; at once if only values differ |
| `e.PostPending()` | | Whether a list still waits |
| `game.ComparePost(old, new)` | Two lists | `PostSame`, `PostValues` or `PostStructure` |

- While a list waits, the old effects stay on screen, and the calls by name know the old ones. The last call wins, and `UpdatePost` changes the list that waits.
- A shader that fails to load does not hold the list up. `Config.OnAssetError` gets the error, and the effect does nothing until the file is repaired.
- What `SetPost` and `SetPostParam` changed stays until the list changes the same value: a player who turned the scanlines off keeps them off while the bloom is tuned. Effects are matched by name. With another shader, or a bloom in place of one, the numbers start from the list. `ResetPost` goes back to the new list.
- After an effect is removed, the Go calls with its name panic and the script calls are errors, so ask `HasPost` first when lists change.
- A list with a problem from the table above is an error, and so is a new final effect while your code has set `e.Post().Final`. Nothing changes then. If your code sets `Final` later, yours is used.

A chain without the engine works the same way: `render.PostChain.Before` is a chain whose passes run before `Passes`, with targets of its own, and whose `Final` is used while the chain has none. Replace the pointer to exchange all of it at once.

### Bloom

`PostChain.AddBloom` appends a ready-made bloom to the chain: the bright parts of the chain so far are shrunk to a half and a quarter of the screen size, blurred there and added back, so they glow. It needs no shader asset, so it works from the first frame.

```go
bloom := e.Post().AddBloom(render.BloomOptions{Threshold: 0.6, Strength: 0.8})
// Later, from a settings system:
bloom.Set(e.Post(), render.BloomOptions{Strength: 1.2})
bloom.SetOff(e.Post(), true) // off
```

| `BloomOptions` field | Meaning (a zero field takes the default) |
| --- | --- |
| `Threshold` | Brightness (the largest of red, green and blue, 0..1) above which a pixel glows, and only the part above it. Default 0.7. |
| `Strength` | Scales the glow added to the frame. Default 1. |
| `Radius` | Distance between the taps of the blur, in pixels of the quarter-size image. Default 1. |
| `Src` | What glows. Zero (`TargetChain`): the chain so far, the whole frame. `TargetGroup(id)`: only the layers of one [layer group](#layer-groups) (see below). |

It declares three targets (half, quarter and a quarter-size scratch image) and five passes. Passes added later see the bloom; the ones before it are what glows. Do not remove or reorder passes before the bloom's, because `Bloom` finds its passes by index. The frame should be opaque; a glow over a transparent pixel is added with matching alpha.

**Glow only for some layers.** To let the layers of a world glow, use the [`glow`](worlds.md#a-layer-that-glows) of a layer or `GroupOptions.Glow`: layers in front cover it. A bloom with `Src` adds the glow of a group to the finished frame instead, over everything. Targets are 8 bits per channel, so a bloom over the whole frame cannot tell a white wall from a white-hot laser: both are 1.0. Put what should glow on layers of their own, make a group of them, and pass it as `Src`:

```go
glow := e.Groups().Add(render.GroupOptions{From: 20, To: 20}) // neon signs, lasers, magic
e.Post().AddBloom(render.BloomOptions{Src: render.TargetGroup(glow), Threshold: 0.3})
```

The group still draws normally; the bloom only reads it, and adds the glow to the whole chain. Bright sprites on other layers stay crisp, and a lower `Threshold` lets the glowing layers glow at any brightness. Add `NoComposite` to the group for a glow without the sprites themselves (a halo map). Costs are a group's ([costs](#costs)) plus the bloom's.

### Layers as pass inputs

`render.TargetGroup(id)` hands a pass the image of a [layer group](#layer-groups) as it was drawn: the group's items over its `Clear`, before its shader and blend. Put the layers an effect needs in a group with `NoComposite` and they reach the screen only through the passes that read them: a mask for an outline or glow, a displacement map for heat haze, a light map to blur before it is applied.

```go
glow := groups.Add(render.GroupOptions{From: 8, To: 8, NoComposite: true}) // glowing sprites live on layer 8
post.Passes = append(post.Passes, render.Pass{
	Shader: blurAdd, // reads the chain as imageSrc0 and the mask as imageSrc1
	Extra:  [3]render.TargetID{render.TargetGroup(glow)},
})
```

The image is always this frame's: a group no item fell into reads as its `Clear` color, not as last frame's pixels. A group is drawn offscreen once per frame however many passes read it. A pass can read a normal (composited) group too, and gets the same raw image. Group images are the screen size; a pass that wants less downsamples into a target, as the bloom does. A group image costs what a group costs (one screen-sized image and one clear); a group that only a pass reads adds no composite draw.


### Previous frame

A running pass that reads `TargetPrevious` sees the chain's output of the last frame, for trails and feedback effects. It costs two more screen-sized images and one more copy per frame, and the images are freed when no running pass reads it any more.

### Keeping a frame

`render.CopyPass(src, out)` returns a pass that copies `src` into the declared target `out` unchanged, with a shader built into the engine (no asset to load). Turn it `Off` after the frame to keep: a skipped pass writes nothing, so `out` holds that frame for as long as the pass stays off, and other passes read it as an input.

```go
still := post.AddTarget(render.Target{})
post.Passes = append(post.Passes,
	render.CopyPass(render.TargetFrame, still), // copies while on
	render.Pass{Shader: freeze, Extra: [3]render.TargetID{still}},
)
// Later, once the frame to keep was drawn:
post.Passes[0].Off = true
```

Room [shader transitions](rooms.md#a-shader) keep the old room this way. The copy costs one draw per frame while it runs and the target one screen-sized image.

### Examples

Vignette: darken towards the corners (Params.x: strength, 0..1):

```kage
//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	p := (src-imageSrc0Origin())/imageSrc0Size() - 0.5 // -0.5..0.5
	d := length(p) * 1.4142                            // 0 in the center, 1 in a corner
	dark := 1 - Params.x*smoothstep(0.4, 1, d)
	return vec4(c.rgb*dark, c.a)
}
```

Screen flash and fade: mix the frame towards a color (Params.rgb: the color, Params.a: how much, 0..1). White for a hit, red for damage, black for a fade-out:

```kage
//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	return vec4(mix(c.rgb, Params.rgb, Params.a), c.a)
}
```

Drive it from a system. A game system reaches it as `ctx.Engine.Post()` (also a world resource):

```go
func FlashSystem(ctx *game.Context) {
	post := ctx.Engine.Post()
	flash := &post.Passes[0].Params
	flash[3] = max(flash[3]-ctx.Time.Dt*4, 0) // fade out
}

// On a hit: post.Passes[0].Params = [4]float32{1, 1, 1, 0.8}
```

### Final pass (window resolution)

Pixel-art games draw at a small logical size that Ebiten scales up to the window. Every pass above runs at that logical size, which is what most effects want. A CRT mask or scanlines need the window's real pixels instead: that is `PostChain.Final`. It runs once per **window** pixel while it draws the scaled frame, so `dst` is in window pixels and `imageSrc0At(src)` samples the frame in logical pixels:

```kage
//kage:unit pixels

package main

var Params vec4

// Params.x: how dark the scanlines are, 0..1.
func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	if mod(floor(dst.y), 2) == 1 {
		return vec4(c.rgb*(1-Params.x), c.a)
	}
	return c
}
```

`game.Engine` runs the final pass through Ebiten's `FinalScreenDrawer`. Without `game`, implement `DrawFinalScreen(screen, offscreen, geoM)` on your `ebiten.Game` and call `renderer.DrawFinal(screen, offscreen, geoM)`. With no final pass (nil, `Off` or not loaded) `DrawFinal` draws the frame with Ebiten's default scaling.

### Costs

A running chain costs one screen-sized copy of the frame plus one draw per pass (over the pass's `Out` image, so a pass into a quarter-size target is cheap), and one or two screen-sized images (two only with two or more running passes). A pass that reads `TargetFrame` after the chain was written twice or more keeps the frame in a third image. Each target in use is one image of its `Scale`. `TargetPrevious` adds two screen-sized images and one copy; a chain with no pass that writes the chain adds one copy. `AddBloom` is five draws and a half, a quarter and a quarter-size image. The final pass is one draw at window size. `Renderer.Stats().PostPasses` counts the passes that ran. Steady-state frames allocate nothing (`TestDrawPostNoAllocs`, `TestDrawPostTargetsNoAllocs`, `TestDrawBloomNoAllocs`).
