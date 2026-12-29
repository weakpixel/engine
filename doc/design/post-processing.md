# Post-processing

How full-screen passes over the finished frame fit into the renderer of [engine-renderer.md](engine-renderer.md), and how the engine changes its named effects while the game runs.
Sprite shaders and layer groups are in [render-effects.md](render-effects.md).

## The chain

`PostChain{Passes []Pass; Targets []Target; Before *PostChain; Final *Pass; Fade gfx.Color}`, `Pass{Shader, Params, Off, Src, Extra, Out}`.
How to use it: [shaders guide](../guide/engine/post-processing.md#post-processing).
Decisions:

- **Game code owns the chain.**
  The renderer keeps the pointer (`SetPost`) and reads it in every `Draw`; `game.Engine` registers it as a world resource so systems change `Params` or `Off` between frames.
  No copy, no per-frame setup.
- **Zero overhead when nothing runs.**
  `Draw` first checks whether any pass is on with a loaded shader.
  If none is, it draws straight onto `dst` and touches no offscreen image; output is identical to a renderer without a chain.
- **Copy, then ping-pong.**
  With passes, `Draw` copies `dst` into the frame image (so the background the caller filled is part of the frame), draws items and groups into it, then runs the passes alternating between the frame image and a second one; the last pass draws onto `dst`.
  The second image exists only for chains with two or more running passes.
  Both follow the screen size like group images.
- **Passes are a small graph.**
  A pass reads `Src` and up to three `Extra` images and writes `Out`: the chain, or a target declared on the chain.
  Targets are typed IDs (`i+1` for `Targets[i]`), not strings, so a typo cannot compile and a pass costs no string compare.
  The chain keeps its ping-pong; targets are separate images sized `ceil(screen/Scale)` and allocated on first use.
  Legacy passes leave all three fields zero and behave and cost as before.
- **Every pass is one `DrawTrianglesShader` quad.**
  `DrawRectShader` needs every source image to have the rectangle's size; `DrawTrianglesShader` in pixel units does not.
  The quad spans `Out` and its source coordinates span `Src`, so downsampling needs no scale uniform: the shader runs per small pixel and `src` is the block corner.
  One code path serves legacy and graph passes; the pixel tests of the old chains prove it renders the same.
  Kage takes the position of `imageSrcNAt` in `imageSrc0`'s texture, which is why the guide maps `src` and adds `imageSrc0Origin()`.
- **The frame survives only when asked for.**
  `TargetFrame` is the first image.
  A pass that writes the chain twice overwrites it in the plain ping-pong, so a chain that reads `TargetFrame` after a chain write gets a third image.
  Chains that do not pay nothing.
- **Previous frame by history images.**
  A running pass reading `TargetPrevious` makes the chain's last pass write one of two history images, which is then copied to the screen (two images and a copy, only then); the pair swaps every frame.
  The first frame and the first after a resize seed the previous image from the current frame, so feedback effects do not flash black.
  The images are freed when no running pass reads it.
- **Groups are input-only targets.**
  `TargetGroup(id)` is `TargetID(-3 - id)`, so `Src` and `Extra` need no new fields and `Pass` keeps its size; the encoding is private to `groupOf`.
  A pass sees the raw group image (items over `Clear`, before shader and blend).
  Each group records the frame it was last cleared in (`Renderer.begun`), and `postInput` begins a group that no item reached this frame, so a pass never reads stale pixels and groups nobody reads cost nothing.
  Writing a group is a panic: group images are written by the queue.
- **Validation per Draw.**
  Running passes are checked each frame (unknown target or group, reading and writing one target, writing `TargetFrame`/`TargetPrevious` or a group); the loop is allocation-free.
  Skipped passes are not checked and write nothing, so their `Out` keeps its last content.
- **Bloom is a helper over this graph, with built-in shaders.**
  `AddBloom` appends three targets and five passes; its Kage sources (`render/shaders/`, embedded) are compiled by the Renderer the first time a pass uses them, through an unexported `Pass` field, so they need no asset scope and no loading frames.
  A compile error panics (it is an engine bug; `TestBuiltinShadersCompile`).
  The glow is 8-bit: Ebiten v2.10 has only RGBA8 images, so HDR targets cannot be built on it.
  `BloomOptions.Src` is the substitute: the bright pass reads a layer group (`TargetGroup`) instead of the chain, so what glows is chosen by layer rather than by brightness above 1.0, and it costs nothing beyond the group, which is drawn offscreen anyway.
- **Passes replace, they do not blend.**
  Each pass uses `BlendCopy` over the whole frame, so no image needs a clear and a pass fully decides each pixel.
- **The final pass is separate** (`Final`, `Renderer.DrawFinal`), because pixel-art games want most effects at the logical resolution and only the CRT mask at window resolution.
  `DrawFinal` has the `ebiten.FinalScreenDrawer` signature and draws one quad of the frame's size placed by Ebiten's `geoM` (`drawShaderQuad`, snapped like `DrawRectShader`; `TestDrawFinalMatchesDrawRectShader`), so the shader runs per window pixel while sampling the frame in logical pixels; without a final pass it calls `ebiten.DefaultDrawFinalScreen`.
- **Own uniform maps.**
  Passes and the final pass each reuse a map built once (see [Shaders](render-effects.md#shaders)), so changing `Params` every frame allocates nothing.
- **Fade without a shader.**
  `Fade` is the renderer's white pixel stretched over the frame with a color scale, drawn after the passes (or straight after the items without them) and before `Final`.
  A built-in fade needs no shader asset to ship or wait for, and costs one draw only while its alpha is above zero.
  The zero value means no fade, unlike a sprite tint, so an untouched chain does nothing.

## Effects by name

`game.Config.Post` is a list of named effects, and a running engine takes another one ([guide](../guide/engine/post-processing.md#changing-the-effects-while-the-game-runs)).
Decisions:

- **The effects have a chain of their own,** `PostChain.Before`, which runs before the passes of the game.
  A `Bloom` finds its passes by index, passes name targets by position, and a room transition remembers where its pass is.
  With the effects at the front of the same list, an added effect would move all of them, and the engine cannot correct the handles that game code holds.
  Each of the two parts has its own targets and its own `Final`, so nothing of the game moves, and a new list is one pointer assignment, so no frame can show a part of it.
- **Values and structure are two calls.**
  `UpdatePost` never changes which passes there are, so a slider can call it in every tick without an allocation.
  `ReconfigurePost` loads and allocates, and takes effect later.
- **A new list takes effect at the start of `Update`,** next to the scene operations and before the schedule.
  Systems, scripts and transitions never see the chain change within their tick, and it also works while a tool pauses the game.
- **It waits for its shaders.**
  An effect does nothing until its shader is loaded, so an exchange at once would show the plain picture for a few frames.
  A failed shader counts as settled, as at the start of a game: it was reported, and a hot reload repairs it.
- **What the game changed wins until the list changes the same value.**
  The engine compares the old list with the new one per value.
  A player who switched the scanlines off keeps them off while someone tunes the bloom, and a tuned value always shows.
  Numbers start over when the shader or the kind changes, because they mean something else then.
- **Each list holds its shaders in a scope of its own.**
  The scope of the old list is released after the exchange, so shaders in both stay loaded and the others are unloaded.
  The startup screen waits for the first list's scope as it does for the global one.
- **A bad list is an error, not a panic,** because it comes from data at run time; `New` still panics.
