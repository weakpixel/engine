# Shaders and layer groups

How custom shaders and layer groups fit into the renderer of [engine-renderer.md](engine-renderer.md).
The API is in the [shaders guide](../guide/engine/shaders.md).
Passes over the finished frame are in [post-processing.md](post-processing.md).

## Shaders

Per-sprite shaders are item data, like the tint: `Item.Shader` (a `gfx.ShaderHandle`) and `Item.Params` (`[4]float32`), filled from `gfx.Sprite`.
How to use them: [shaders guide](../guide/engine/shaders.md).
Decisions:

- **Fields on `Sprite`, not a separate component.**
  Views have no exclusion filter, so a `Material` component would need a per-entity lookup in `SpriteExtract` or a second extract that queues shaded sprites twice.
  As fields, an effect toggles without an archetype move, and GOD files get them through the schema.
  `Params` is `omitzero`, so existing GOD files stay valid.
- **One `vec4` of parameters.**
  A fixed block keeps items pointer-free and the queue 0 allocs.
  Effects that need more data than four floats belong in a texture or, later, a layer shader.
- **Shaded quads in the quad batch, from the frame's sub-image.**
  A shaded sprite is a quad of its image's size placed by the same `GeoM` as `DrawImage`, drawn with `DrawTrianglesShader32`; the sprite's sub-image is `Images[0]`, so `imageSrc0At` is clipped to the frame and `imageSrc0Origin`/`imageSrc0Size` are the frame, exactly as with the `DrawRectShader` call it replaced (see [Batching](engine-renderer.md#batching)).
  A nil shader (zero, loading, failed) takes the plain path, which keeps the placeholder rule.
- **Uniforms without allocations.**
  Ebiten takes uniforms as `map[string]any`, and storing a fresh value in it boxes and allocates.
  The renderer builds the map once with a `[]float32` behind `Params` and overwrites its elements per draw.
  Ebiten ignores names a shader does not declare, but panics on a type mismatch, so the shader loader draws each new shader once into a 1x1 image with the same map and turns that panic into a load error.
- **Canvases take shaders too.**
  `drawCanvas` branches into `drawShaded` like `drawSprite`, so a chunked tile layer's shader runs on the baked chunk image each frame.
  The chunk is baked without the shader (`bake` paints plain tile items), otherwise `Time` would be frozen into the image.
  Particles needed no renderer work: `particles.Extract` already queues one `KindSprite` item per particle, so the emitter's `Shader` and `Params` ride on it, and consecutive particles of one frame share a shaded batch.
  A tile layer's shader is an optional map dependency (property `shader`): a missing or broken one is reported by the shader asset and the layer draws unshaded.
- **Text, nine-slices and shapes through a scratch image.**
  These kinds are several quads (or Ebiten's text drawing), so a shader run per quad would see one glyph or panel piece and could not outline or dissolve the whole item.
  A shaded one is drawn white, at scale 1 and unrotated, into a renderer-owned scratch image with a 4 pixel transparent margin, and that region is drawn as one shaded quad with the item's transform, tint, blend and `Params`, so the shader contract is the one of sprites (`render/shade-scratch.go`).
  The scratch image grows to the next power of two and never shrinks, and the region sub-images are cached by size, so a steady frame allocates nothing of its own.
  The cost is two flushes per item: shaded items of these kinds never batch, which is fine for the few titles and panels that need it.
  Local pixels rather than screen pixels keep the scratch size independent of zoom and make the shader see the same texels at every scale, as for sprites.
  A parallax panel goes the same way with its whole frame, not only the part in view, so a shader that fades the frame's edge does not fade the edge of the screen; the shader then runs only for the part inside the panel's clip, so it cannot paint outside the frame or the room.
- **A second image as a sprite handle.**
  `Item.Aux` (from `gfx.Sprite.Aux`) is a `gfx.SpriteHandle`, so the second image is any loaded image or atlas frame and needs no new asset kind or store.
  It goes into `Images[1]` of the shaded batch and is part of the batch key.
  Ebiten's pixel mode allows source images of different sizes (texel mode does not), and it passes each image's region as uniforms, so an atlas frame works as is; `imageSrc1At` takes `imageSrc0Origin` plus a position in that region, which the guide shows.
  A zero, loading or failed handle gives no image rather than the placeholder sprite, so a mask or noise shader degrades to "nothing" instead of sampling a checkerboard.
  One image, not three: a sprite with more inputs is rare enough to pack them into one texture.
- **A built-in `Time` uniform, set once per frame.**
  Every uniform map also holds a `Time` entry, and all of them point at the same one-element `[]float32`, so `Renderer.SetTime` writes one float and every shader of the frame (sprite, group, pass, final) sees it, with no allocation.
  `Time` is a `float`, so the loader check covers it too.
  The renderer does not read a clock: whoever drives it decides what time means.
  `game.Engine` passes simulation time (tick durations summed by `Update`) interpolated with the draw's alpha, so shader motion is as smooth as interpolated positions, stops when updates stop, and is reproducible in replays; a wall clock would keep running while the game is paused and differ between runs.
  It is a `float32` in seconds; precision loss after hours is left to the shader (`mod`) rather than wrapped by the engine, because no period suits every effect.

## Layer groups

A `GroupConfig` maps disjoint layer ranges to offscreen images (`GroupOptions`: `From`..`To`, `Shader`, `Params`, `Blend`, `Clear`, `SampleBelow`).
How to use them: [shaders guide](../guide/engine/post-processing.md#layer-groups).
Decisions:

- **Ranges of layers, not a per-layer flag.**
  Layers already order the queue, so a group's items are contiguous after `Sort`.
  `Draw` walks the groups (sorted by `From`) alongside the items: when an item's layer enters a group the target switches to the group image, when it leaves the image is composited onto the screen.
  No per-item lookup, no second pass over the queue.
  Ranges may not overlap (panic), so there is no nesting.
- **Screen-sized images, reused.**
  One image per group at the logical screen size, reallocated only when that size changes.
  Clearing it each frame is one fill.
  A copy for `SampleBelow` is one more image shared by all groups.
- **Empty groups still composite when `Clear` is visible.**
  A light map with an ambient color must darken the scene even on a frame with no light sprites; a transparent group with no items is skipped, so an unused group costs nothing.
- **`ShadeEmpty` for shaders that draw on their own.**
  Fog on a world layer without tiles must show, but the shader of a pause screen must not run while no pause screen is open.
  The renderer cannot tell the two apart, so world layer effects set it, except those of screen layers.
- **A hidden group is skipped.**
  The queue remembers what its last `Sort` dropped, so an empty group whose layers are all hidden or below the scene stack's floor draws neither its `Clear` nor its shader.
- **`NoComposite` instead of a second "layer to target" mechanism.**
  Groups already route a layer range into an offscreen image with no per-item cost; what was missing was reading that image from a pass and skipping its composite.
  A `NoComposite` group never composites, not even empty with a visible `Clear`, and is not counted in `Stats.Groups`.
  Group images are the logical screen size; reduced-resolution layers would need a scaled transform per item and are not built.
- **`BlendMultiply`** (`dst = src*dst + dst*(1-srcAlpha)`) is the light-map blend: a group cleared to the ambient color, with additive light sprites, multiplied onto the scene.
  It is also usable per item (shadows).
- **`BlendScreen`, `BlendSubtract`, `BlendLighten`, `BlendErase`** are fixed-function Ebiten blends on premultiplied colors (screen: factors One / OneMinusSourceColor; subtract: ReverseSubtract; lighten: Max; erase: `BlendDestinationOut`), so they batch like the others.
  **No Darken:** the Min operation ignores blend factors, so the all-zero transparent parts of a sprite or group image would black out the destination.
  **No overlay or soft light:** they need the destination inside a non-linear formula, which is what `SampleBelow` shaders are for.
  `Erase` belongs inside a group (fog of war, flashlights); a group's own `Blend` may be Erase too, which erases to the window background.
- **The group shader is a normal Kage shader** with the same `Params` uniform map as sprite shaders (built once, 0 allocs), drawn as one screen quad with `DrawTrianglesShader32` (`drawShaderQuad`, shared with post passes and the final pass).
  `imageSrc1` is the copy of the scene below, when asked for: sampling `dst` directly is not possible in Ebiten.
- **`Set` between frames.**
  Changing `Params`, `Shader`, `Blend` or `Clear` allocates nothing (the clear color is boxed once per change), so systems can animate groups every tick.
  `game.Engine` registers its `*GroupConfig` as a world resource for that.
