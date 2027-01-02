# Rendering (`extract` + `render`)

```
components --extract (Update)--> render.Queue --Renderer.Draw (Draw)--> screen
```

## Extract systems

Each system caches resources in `Init` and pushes `render.Item`s in `Run` (0 allocs).

| System | Queues | Notes |
| --- | --- | --- |
| `NewAssetSystem(w)` | | runs `Server.Update`; publishes `*asset.Events` |
| `NewSnapshotTransforms(w)` | | `Transform.Snapshot` for every entity; **first** stage of the tick. Use `.Run` |
| `ResetQueue` | | empties the queue; plain func |
| `tilemap.NewTilemapExtract(w)` | world tiles | `tilemap.TileLayer`: one item per visible cell, or per visible chunk of a `Chunked` layer, culled, parallax, animated tiles; **before** `SpriteExtract` ([tilemaps.md](tilemaps.md)) |
| `NewSpriteExtract(w)` | world sprites, screen sprites | world ones culled against the camera with the sprite's size, scale and pivot taken into account (counted in `Queue.Culled`), so a large glow draws until its edge leaves the view; `gfx.ScreenSpace` ones in screen space, not culled; skips `Hidden`; field `Margin` |
| `NewNineSliceExtract(w)` | world and screen nine-slice panels | world ones culled by pivot with the panel's size added; screen ones as for sprites; skips `Hidden`; field `Margin` ([components.md](components.md#nineslice)) |
| `NewParallaxPanelExtract(w)` | world and screen parallax panels | scrolls the images of `gfx.ParallaxPanel` by the tick's time; one item per panel, culled by its frame and its room; skips `Hidden` ([components.md](components.md#parallaxpanel)) |
| `NewLabelExtract(w)` | world text, screen text | no culling; screen space with `gfx.ScreenSpace` |
| `NewDebugExtract(w)` | world shapes | from `gfx.DebugShape` (culled by size and counted like sprites), the collider outlines of `gfx.DebugOutlines` and the shapes queued on `gfx.DebugDraw` this tick |
| `NewSortQueue(w)` | | sorts; **last** |

```go
s.AddRunner(extract.NewSpriteExtract(w), extract.NewLabelExtract(w))
```

Culling reads the size of sprites from the `*render.Stores` resource. Without it, sprites and particles are culled by their position alone: set `Margin` to about half the largest sprite, so edges don't pop.

### Writing your own

1. A struct with a prebuilt view and a `resources` value.
2. `Init` caches resources; `Run` loops the view and calls `queue.Push` (no lookups or allocations). If it culls, it culls against `cam.DrawBounds(screen.Size)` (see [Camera](#camera)) and reports the number of skipped items once per `Run` with `queue.AddCulled(n)`. `Stores.Sprites.InView(bounds, id, pos, origin, scale)` tests a sprite with its size.
3. Add it with `AddRunner` between `ResetQueue` and `SortQueue`. With `game.Engine`, add it with `Engine.AddExtract(...)` ([engine.md](engine.md)); a system in `StagePost` runs before `ResetQueue` empties the queue, so its items never draw.
4. Add an extract test and a check in `TestTickNoAllocs` (`extract`).

```go
q.Push(render.Item{Kind: render.KindRect, Space: render.WorldSpace, Pos: p,
	Size: gfx.Vec2{X: 10, Y: 10}, Color: gfx.RGBA(255, 0, 0, 255)})
```

`Queue` API: `Reset`, `Push(Item)`, `PushPanel(Item, Panel)` (a parallax panel with its images), `Sprite(layer, id, pos, prev) *Item` (push a sprite and tweak it), `Len`, `At(i)`, `Sort(cfg, sprites)`, `AddCulled(n)`/`Culled()` (the tick's culled count, cleared by `Reset`). Item `Kind`, `Space` and `Blend` values are in [kinds.md](kinds.md).

## Draw order

1. `Layer`, ascending.
2. `SortY`, but only in layers marked `YSort`.
3. The sprite's shader (unshaded sprites first), then its texture slot: this keeps batches together, because the renderer only batches consecutive quads with the same texture and blend mode (see [Batching](#batching)). Placeholders share texture slot 0 and sort first, together with [canvas](#canvases) items. Needs `*render.Stores`.
4. Equal items keep insertion order. Tiles are queued before sprites, so in a layer without `YSort` they draw under the sprites of the same layer. A tile's `SortY` is the bottom of its cell.

```go
layers := &render.LayerConfig{}
layers.Set(1, render.LayerOptions{YSort: true}) // top-down actors: lower on screen = in front
ecs.SetResource(w, layers)
```

Configure layers before the first tick. For Y-sorted sprites, `SortY` is the entity's `Pos.Y`; a sprite or panel with a `hierarchy.Parent` uses its root's Y, nudged to the front or back of it ([hierarchy.md](hierarchy.md#y-sorted-layers)).

### Hidden layers

`layers.SetHidden(layer, owner, true)` stops a render layer from drawing: `Queue.Sort` drops its items (counted as culled, no allocations). Two owners keep separate flags, `render.HideGame` for the game and `render.HideEditor` for the level editor, so neither undoes the other; a layer draws when no owner hides it. `Hidden(layer)` reports any owner, `HiddenBy(layer, owner)` one. Worlds hide a whole band this way ([worlds.md](worlds.md#layers)).

| Panic | When |
| --- | --- |
| `render: SetHidden: unknown owner` | An owner other than `HideGame` or `HideEditor` |

### Layers without effects

`layers.SetPlain(true)` draws every layer without its effects: all [layer groups](post-processing.md) draw as if they were `Off`, and tile and image layers draw without their own shader. The options of the groups stay as they are, so `SetPlain(false)` brings the effects back. Shaders of single sprites, panels and labels stay, and so do `NoComposite` groups. The [level editor](editor.md) uses it.

## Camera

A plain value you write each tick; the renderer reads a copy. To follow an entity without writing a camera system, use the follow camera: [camera.md](camera.md).

```go
cam := &render.Camera{Zoom: 2, Pos: gfx.Vec2{X: 400, Y: 300}}
// first in the tick, BEFORE moving it:
cam.Snapshot()
cam.Pos = target
```

| Field | |
| --- | --- |
| `Pos` | world point at the viewport center |
| `Prev` | the view (`Pos`, `Zoom`, `Rotation`) at the previous tick, a `render.CameraPose`; zero = none (no blending) |
| `Zoom` | world units to pixels; 0 = 1 |
| `Rotation` | radians, clockwise |
| `Viewport` | screen region to draw into; zero = whole screen |
| `PixelSnap` | round the drawn view to whole pixels; for pixel art, see [Pixel-perfect pixel art](#pixel-perfect-pixel-art) |

Methods (all take the logical screen size, `image.Point`, except `At`): `WorldToScreen`, `ScreenToWorld` (mouse picking), `WorldBounds` (the view at `Pos`), `DrawBounds` (culling: the union of the previous and the current view, which covers every frame drawn during the tick), `ViewportRect`, `At(alpha)` (blended copy), `Snapshot` (record the view in `Prev`), `Jump` (clear `Prev`, for cuts), `PrevPose`. With `PixelSnap`, `WorldToScreen`, `ScreenToWorld`, `WorldBounds` and `DrawBounds` use the rounded view, so picking and culling match the drawn pixels.

```go
mouse := cam.ScreenToWorld(gfx.Vec2{X: float32(mx), Y: float32(my)}, screen.Size)
```

### Pixel-perfect pixel art

Nearest-neighbour sprites at a fractional `Zoom` draw some texels one pixel wide and others two. If the camera also sits at a sub-pixel position, which texels get the extra pixel changes from frame to frame while it moves, and tiles seem to swim. It is worse when zoomed out, where one pixel more is a larger share of a texel. For pixel art:

- Set `PixelSnap`. The renderer rounds the view once per frame, after blending, so that viewport center − `Pos`·`Zoom` is a whole number of pixels (the view moves by at most half a pixel per axis). Every world point then keeps its sub-pixel phase on screen, and the world moves as a whole. It is ignored while `Rotation` is not 0.
- Set `PixelSnapZoomed` instead when the camera follows a hero smoothly and the zoom is a whole number most of the time. It rounds only while the zoom is not a whole number. At a whole zoom nothing shimmers anyway, and with `PixelSnap` the hero can wobble by a pixel there, because the hero and the view are rounded on their own.
- A [script game](script-games.md) sets these with `"pixelSnap": "always"` or `"zoomed"` under `screen` in [`game.json`](game-config.md), or with `engine.PixelSnap("zoomed")`.
- While the zoom itself changes, as on the way into a [camera zone](camera.md#camera-zones), the texels still shift.
- Prefer whole-number `Zoom` values. With `PixelSnap` a fractional zoom no longer shimmers, but its uneven texels stay visible, and the world scrolls by uneven pixel counts (6, 7, 6, 7…).
- Use `Layout.Integer` (see [Layout](#layout)) so the logical screen scales to the window by a whole number too.

## Interpolation

The simulation runs at a fixed TPS; `Draw` at the display rate. Items carry their previous position in `Item.PrevPos` (used when `HasPrev` is set) and the camera its previous view in `Camera.Prev`, and the renderer blends them to the current ones by `alpha`: positions and zoom linearly, the camera rotation along the shorter arc. Item rotation and scale do not blend; they step at the tick rate. An item without `HasPrev`, and a camera with a zero `Prev`, are drawn as they are.

- `SnapshotTransforms` and `Camera.Snapshot` must run in the first stage.
- Entities need no setup: a new `Transform` has no previous pose, so it is drawn where it is. Use `Transform.Teleport` to place an entity without blending, and `Camera.Jump` for a camera cut.
- An extract system that queues a moving item sets its previous position with `Item.MovedFrom(prevPos)` (or `PrevPos` and `HasPrev`); a static item leaves `HasPrev` unset.
- With `Camera.PixelSnap`, the blended camera is rounded after blending, once per frame. Rounding `Pos` in the tick would not help: blending two rounded positions gives a sub-pixel position again.
- Extract systems cull against `Camera.DrawBounds`, the previous and the current view, so the trailing screen edge isn't missing anything while the camera moves or zooms.

## Layout

```go
func (g *Game) Layout(w, h int) (int, int) {
	lw, lh := render.Layout{Width: 320, Height: 180, Integer: true}.Size(w, h)
	g.screen.Size = image.Pt(lw, lh)
	return lw, lh
}
```

`Integer` scales by a whole number for pixel-perfect art: the logical size grows to fill the window at the largest integer scale that fits `Width` x `Height`.

## Renderer

```go
r := render.NewRenderer(render.StoresOf(srv))
r.Draw(screen, queue, cam, alpha)
r.SetGroups(groups) // optional: layer groups, see below
r.SetPost(post)     // optional: post-processing, see below
r.SetCanvases(c)    // optional: pre-rendered images, see below
r.Stats() // see the table below
```

Sprites (shaded or not) and shapes reuse draw options (0 allocs). Shapes are scaled copies of a 1x1 image. Text may allocate. Tests that read pixels need `-tags ebitentest` and a display.

### Batching

The renderer batches for you; there is nothing to enable. Unshaded sprites, tiles, particles, the nine pieces of a nine-slice panel and the edges of rects and lines are quads, and consecutive quads with the same target, texture and blend mode are drawn with one `DrawTriangles` call instead of one `DrawImage` call each. Tint, position, rotation, scale and flips do not break a batch. To keep batches long:

- Put sprites that are drawn together into one atlas: all frames of one texture batch, all tiles of one tileset too.
- Keep additive or multiply sprites (particles, lights; see [particles.md](particles.md)) on their own layer, so they do not alternate with normal ones.
- Text, circles and layer group boundaries end the current batch, and so does every shaded text, nine-slice or shape ([shaders guide](shaders.md#text-panels-and-shapes)). Shaded sprites batch among themselves: consecutive ones with the same shader, frame, blend mode, `Params` and `Aux` image are one draw call (particles of one effect, for example), and a different frame or `Params` starts a new one ([shaders guide](shaders.md#performance)). In a Y-sorted layer, sprites of different textures interleave by Y and batch less.

`Stats.Quads` counts the batched unshaded quads, `Stats.ShadedQuads` the shaded ones, and `Stats.DrawCalls` the calls they took: 10,000 tiles of one tileset are one draw call.

## Canvases

A `render.Canvases` holds offscreen images that a system paints once and then draws as one `KindCanvas` item per frame, instead of re-queuing what they show. `tilemap` uses it for [chunked layers](tilemaps.md#chunk-pre-rendering). `game.Engine` creates one (`Engine.Canvases()`, also a World resource) and gives it to its renderer; without the engine:

```go
canvases := render.NewCanvases(render.StoresOf(srv))
ecs.SetResource(w, canvases)
r.SetCanvases(canvases)

id := canvases.New(256, 256)  // transparent; reuses a freed image of that size
canvases.Paint(id, &paintQueue) // clears it, draws the queue now, unsorted; (0,0) is the top-left corner
q.Push(render.Item{Kind: render.KindCanvas, Canvas: id, Pos: p, Scale: gfx.Vec2{X: 1, Y: 1}})
canvases.Free(id)               // the ID and its copies go stale
```

- `Paint` draws the items like `Draw` with a camera centered on the canvas, so world and screen space both are canvas pixels; interpolation is off. Sprites that are not ready paint their placeholder, so paint once they are ready. It runs on the game goroutine, in `Update` or `Draw`.
- A canvas item uses `Pos`, `PrevPos`, `Rot`, `Scale`, `FlipX/Y`, `Color`, `Blend` and `Origin` (a fraction of the canvas size; zero is the top-left corner); `Shader`, `Params` and `Aux` draw it through a shader like a sprite. A zero or stale ID, or a renderer without canvases, draws nothing.
- Each canvas is its own image, so each canvas item is its own batch (Ebiten may still merge canvases that share one of its internal atlas pages).
- `Len()` and `Bytes()` (4 bytes per pixel) report what is allocated. Up to 16 freed images are kept for reuse by `New`.
- Panics: `render: canvas size` (`New` with a non-positive side), `render: stale canvas` (`Paint` with a zero or freed ID).

## Stats and the overlay

`Renderer.Stats()` describes the last `Draw`:

| Field | Counts |
| --- | --- |
| `Items` | Queue items drawn. |
| `DrawCalls` | Ebiten draw calls issued; a batch of quads is one (Ebiten may merge consecutive calls into fewer GPU batches). |
| `Quads` | Unshaded quads drawn through batches: one per unshaded sprite, one per edge of a rect or line. `Quads` much larger than `DrawCalls` means batching works. |
| `ShadedQuads` | Sprites and canvases drawn through their shader, one quad each. |
| `ShaderDraws` | Draw calls that went through a shader: batches of shaded quads, shaded layer group composites and post passes. |
| `Groups` | Layer groups composited. |
| `PostPasses` | Post-processing passes that ran, the final pass of `DrawFinal` included ([post-processing](post-processing.md#post-processing)). |
| `Placeholders` | Sprite items that drew the placeholder sprite: zero, stale, loading or failed handle. A count that stays above zero usually means a wrong asset key. Text with the default font does not count. |
| `Culled` | Items the extract systems skipped because they were outside the camera bounds (`Queue.Culled`). `SpriteExtract` and `DebugExtract` report it; `TilemapExtract` never visits cells outside the view, so off-screen tiles do not count. Hidden sprites are not culled. |

`render.StatsOverlay` draws those numbers, plus FPS and TPS, as a small text panel with Ebiten's debug font (no font asset needed):

```go
var overlay render.StatsOverlay // zero value: top-left corner; set Pos to move it
// at the end of Draw, after r.Draw:
overlay.Draw(screen, r.Stats())
```

`game.Engine` draws one when `Config.StatsOverlay` is `game.StatsRender` or after `SetStatsOverlay(game.StatsRender)`; its other page, `StatsTiming`, shows [where a tick spends its time](dev-tools.md#timing). The overlay is a debug aid: it allocates one string per frame. `Renderer.Draw` itself stays allocation-free. [Screenshots](dev-tools.md#screenshots) never contain the overlay.

## Shaders

Sprites can be drawn through a Kage shader: set `Sprite.Shader` (or `Item.Shader`) and drive it with `Sprite.Params`. Unshaded sprites sort first in a layer, and shaded ones group by shader. The [shaders guide](shaders.md) covers writing shaders, examples and costs.

## Layer groups

A `render.GroupConfig` draws a range of layers into an offscreen image and composites that image onto the layers below, optionally through a shader and with a blend mode. That is how a shader applies to a whole layer (water, fog) and how light maps work. `game.Engine` creates one: `e.Groups()`. A group with `NoComposite` is never composited; post passes read it with `render.TargetGroup` (masks, displacement and light maps). Details and examples: [shaders guide](post-processing.md#layer-groups).

## Post-processing

A `render.PostChain` runs full-screen shader passes over the finished frame, and an optional final pass at window resolution through `Renderer.DrawFinal` (for `ebiten.FinalScreenDrawer`). `game.Engine` creates one and wires both: `e.Post()`. `PostChain.Fade` covers the frame with a color (screen fades and flashes without a shader). Passes can also read several images and write offscreen targets (`PostChain.AddBloom` is built on that). Details and examples: [shaders guide](post-processing.md#post-processing). A `game.ShotGame` [screenshot](dev-tools.md#screenshots) contains the passes and the fade, a `game.ShotWindow` one the final pass too.

## Without game.Engine

A game can skip `game.Engine` and wire the pieces itself. A complete minimal game, one sprite on screen:

```go
package main

import (
	"image"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

type Game struct {
	world      *ecs.World
	sched      system.Schedule
	queue      *render.Queue
	cam        *render.Camera
	renderer   *render.Renderer
	layout     render.Layout
	screen     *extract.Screen
	lastUpdate time.Time
}

func NewGame() *Game {
	g := &Game{
		world:  ecs.NewWorld(),
		queue:  &render.Queue{},
		cam:    &render.Camera{},
		layout: render.Layout{Width: 320, Height: 180},
		screen: &extract.Screen{},
	}

	// 1. Assets: a server, the render loaders, the stores the renderer reads.
	srv := asset.NewServer(asset.Options{FS: os.DirFS("assets"), Workers: 2})
	render.RegisterLoaders(srv, render.LoaderOptions{})
	stores := render.StoresOf(srv)
	g.renderer = render.NewRenderer(stores)

	// 2. Resources the engine systems read.
	ecs.SetResource(g.world, srv)
	ecs.SetResource(g.world, g.queue)
	ecs.SetResource(g.world, g.cam)
	ecs.SetResource(g.world, g.screen)
	ecs.SetResource(g.world, &stores) // optional: lets SortQueue batch by texture

	// 3. Schedule: assets first, snapshot, your systems, extract, sort last.
	g.sched.AddStage("assets")
	g.sched.AddRunner(extract.NewAssetSystem(g.world))
	g.sched.AddStage("pre", extract.NewSnapshotTransforms(g.world).Run)
	// ... your systems ...
	g.sched.AddStage("render-prepare", extract.ResetQueue)
	g.sched.AddRunner(extract.NewSpriteExtract(g.world), extract.NewLabelExtract(g.world))
	g.sched.AddRunner(extract.NewSortQueue(g.world))

	// 4. Spawn something.
	hero := render.LoadSprite(srv.Global(), "player.png")
	ecs.NewEntity2(g.world,
		gfx.Transform{Pos: gfx.Vec2{X: 160, Y: 90}},
		gfx.Sprite{ID: hero},
	)
	return g
}

func (g *Game) Update() error {
	g.sched.Run(g.world, time.Second/time.Duration(ebiten.TPS()))
	g.lastUpdate = time.Now()
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	alpha := min(time.Since(g.lastUpdate).Seconds()*float64(ebiten.TPS()), 1)
	g.renderer.Draw(screen, g.queue, g.cam, alpha)
}

func (g *Game) Layout(outW, outH int) (int, int) {
	w, h := g.layout.Size(outW, outH)
	g.screen.Size = image.Pt(w, h)
	return w, h
}
```

The full wiring is compiled in [extract/example_test.go](../../../render/extract/example_test.go).

### The frame contract

| Phase | Does | Touches |
| --- | --- | --- |
| `Update` (fixed TPS) | runs the schedule; the last stages fill `render.Queue` | World, queue |
| `Draw` (display rate) | `Renderer.Draw(screen, queue, cam, alpha)` | queue, camera, asset stores only |

Schedule order matters:

1. `assets`: `extract.AssetSystem` commits loaded assets (first).
2. `pre`: `SnapshotTransforms` records every Transform's pose in `Prev`, and `cam.Snapshot()` the camera's view (before anything moves).
3. your input, simulation, animation (`anim.AnimationSystem`) and camera systems.
4. `ResetQueue`, then the extract systems.
5. `SortQueue` (last).

`Draw` blends the previous pose to the current one by `alpha`, so a 60 TPS simulation looks smooth at any refresh rate. See [Interpolation](#interpolation).

### Resources

| Resource | Needed by | Notes |
| --- | --- | --- |
| `*asset.Server` | `AssetSystem`, `AnimationSystem` | publishes `*asset.Events` each tick |
| `*render.Queue` | all extract systems, `SortQueue` | |
| `*render.Camera` | extract systems (culling) | you write it each tick |
| `*extract.Screen` | extract systems (culling) | set from `Layout` |
| `*render.LayerConfig` | `SortQueue` (optional) | Y-sort per layer |
| `*render.Stores` | `SortQueue` (optional) | `render.StoresOf(srv)`; batches by texture |
| `*render.Canvases` | `TilemapExtract` (optional) | `render.NewCanvases(stores)`, also `Renderer.SetCanvases`; [chunked tile layers](tilemaps.md#chunk-pre-rendering) |

A missing required resource panics in `Init` with an `ecs:` message.
