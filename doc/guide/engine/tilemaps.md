# Tilemaps

The engine's tile model: a `tilemap.Map` is a grid of tile **cells** in drawable layers, drawn through the render queue (flips, animated tiles, offsets, opacity and tint, parallax, culling, 0 allocs per tick). A map is one room of a [world](worlds.md): its asset key is `<file>.world.json#<room>`.

| Package | Job |
| --- | --- |
| `tilemap` | The asset types `Tileset` and `Map`, the `TileLayer` component, `Spawn`, `TilemapExtract`, the cell and shape types, the collision grid. |
| `tiled` | Decodes the tilesets, see [tiled.md](tiled.md). |

## Quick start

With `game.Engine` the loaders and the extract are already wired:

```go
e.Start(func(e *game.Engine) {
	r, err := e.LoadRoom("forest.world.json", "start", tilemap.SpawnOptions{})
	if err != nil {
		log.Fatal(err)
	}
	// r.Spawned() turns true in the tick the room is loaded.
})
```

Without it: `tilemap.RegisterLoaders(srv)` after `render.RegisterLoaders`, load a map, spawn it once it is ready, and add `tilemap.NewTilemapExtract(w)` to the render stage **before** `extract.NewSpriteExtract(w)`:

```go
render.RegisterLoaders(srv, render.LoaderOptions{})
tilemap.RegisterLoaders(srv) // after render: tilesets use render.Atlas

h, err := tilemap.LoadMapSync(srv.Global(), "forest.world.json#start")
layers, err := tilemap.Spawn(w, tilemap.MapStoreOf(srv), h, tilemap.SpawnOptions{BaseLayer: 0})

s.AddStage("render-prepare", extract.ResetQueue)
s.AddRunner(tilemap.NewTilemapExtract(w), extract.NewSpriteExtract(w))
```

`TilemapExtract` needs the resources `*render.Queue`, `*render.Camera`, `*extract.Screen` and `*asset.Server`. [Chunked layers](#chunk-pre-rendering) also need `*render.Canvases`, given to the renderer with `SetCanvases`; `game.Engine` sets both up.

`LoadMap`, `LoadMapSync`, `HoldMap` and `tilemap.MapStoreOf(srv)` work like for the other asset kinds ([assets.md](assets.md#game-facing-handles)).

## The Map value

A `Map` is self-contained and read-only. Pointers into it follow the `Store.Get` rule (valid until the next `Server.Update`).

| Field | |
| --- | --- |
| `TileW`, `TileH` | cell size in pixels |
| `Layers []Layer` | the **drawable** layers (`Tiles`, `Image`), bottom to top |
| `Tilesets []MapTileset` | `First` (the first tile id of the tileset), `Tileset`, `Name` (its id in the world) |

A `Layer` has `Kind`, `Name`, `Offset`, `Opacity`, `Tint`, `Parallax` and `Visible`, the `Shader` and `Params` of a [shaded layer](shaders.md#tile-layers), and per kind:

- tile layers: `Origin`, `W`, `H`, `Cells []Cell`. `Origin` is the cell of `Cells[0]` and can be negative. The memory cost is `W*H*4` bytes per layer.
- image layers: `Image` (a `gfx.SpriteHandle`), `ImageSize`, `RepeatX`, `RepeatY`.

`DataOnly` marks a layer that is never spawned or drawn but still answers queries and feeds collision grids: a [world](worlds.md#layers) tile layer with `dataOnly`. `m.LayerIndex(l)` returns the index of a layer pointer (as `LayerFor` gets it) in `m.Layers`, -1 for another pointer.

A `Cell` is a `uint32`: a map-wide tile id (0 is empty) and the flip bits. `c.Tile()` is the id, `c.Flip()` the `tilemap.Flip` (`FlipH`, `FlipV`, `FlipD`). Tile ids are dense: tileset `i` owns the ids from `Tilesets[i].First` on.

### Query API

```go
m := tilemap.MapStoreOf(srv).Get(h)

l, ok := m.LayerByName("main")
tile, ok := m.Tile(id)              // O(1): the map keeps an id table
id, flip, ok := m.Cell(l, cx, cy)   // map cells
id, flip, ok = m.CellAt(l, pos)     // map pixels (layer offset applied)
r := m.Bounds()                     // map pixels
```

`Bounds` is the room's size from `(0, 0)`. Add the map's world position to place it: `game.Room.Bounds()` does that.

A `Tile` has `Sprite`, `Size`, `Offset`, `Scale`, `Shapes` (`[]tilemap.Shape`, collision shapes in tile pixels) and `Anim`/`AnimTotal`. `tile.FrameAt(clock)` is the sprite shown at a time. Tiles share their slices with the tileset: don't modify them. `Class` and `Props` are what the tileset file says about the tile ([tile properties](tiled.md#tile-properties)). To find the tile at a position in a game, use `Room.TileAt`.

A `Shape` has a `Kind` (`ShapeRect`, `ShapeEllipse`, `ShapePolygon`, `ShapePoint`), `X`, `Y`, `W`, `H`, `Rotation` (degrees) and `Points` (polygons), in tile pixels.


### Collision grid

`NewCollisionGrid` turns the tiles' collision `Shape`s into a solid-cell lookup for the broad phase of tile collision. Build it once the map is Ready:

```go
ct, _ := m.LayerByName("collider-tiles")
grid := tilemap.NewCollisionGrid(m, ct) // no layers: every tile layer, hidden ones included

grid.At(cx, cy)            // tilemap.CollisionNone, CollisionPartial or CollisionFull
grid.Solid(cx, cy)         // At != CollisionNone
grid.SolidAt(pos)          // world pixels (see below); CollisionAt(pos) and CellOf(pos) too
grid.CellRect(cx, cy)      // the cell in map pixels
for cell, c := range grid.SolidIn(box) { ... } // solid cells a box (map pixels) overlaps
grid.Set(cx, cy, tilemap.CollisionNone)         // a wall broke; the map is unchanged
```

- Cells are map cells and positions map pixels, the space of objects. Each layer's `Offset` is applied when the grid is built, so `grid.SolidAt(pos)` takes no layer, unlike `CellAt`. Parallax is ignored.
- Each shape is placed the way the tile is drawn (bottom-left anchor, `tileoffset`, grid scale, flips) and marks every cell its bounding box overlaps. **`CollisionFull`** is a cell covered by one rectangle (rotation a multiple of 90°); **`CollisionPartial`** is any other overlap; its exact shapes are kept (see below). A tall tile's shapes mark the cells above it; shapes outside the layers' grids are dropped.
- Edges within 1/64 px of a cell boundary count as on it, so Tiled's rounding noise (a `y` of `-0.0037`) does not spill into the next cell.
- **World origin.** Positions and cell rectangles of the grid are world pixels: map pixel (0, 0) sits at `WorldOrigin()`, zero by default. `NewCollisionGridAt(origin, m, layers...)` builds a grid for a map placed at `origin` (a map spawned at `Pos` (-320, 64) uses it), and `SetWorldOrigin` moves it later (a moving platform made of tiles; cost O(shapes)). `Origin` is something else: the first cell of a layer's grid.
- **Exact shapes.** A partial cell keeps the shapes that overlap it, placed like the tile is drawn and moved by the world origin: `grid.Partial(cx, cy)` and `grid.Shapes(cx, cy)` (`[]collision.TileShape`, read-only, no allocation). Rectangles stay boxes, circles stay circles, other ellipses become a 24-sided polygon inside them, and a concave polygon is split into convex parts. A point has no shape; a partial cell without shapes (made by `Set`) counts as a full box. A `Space` tests colliders against these shapes ([collision.md](collision.md#tile-grids)).
- **Categories of tiles.** `NewCategoryGrids(origin, m, layer, "wall")` builds a grid for each [collision category](worlds.md#layers) in one layer: `wall` for its tiles, and the others for tiles that name their own. `NewCollisionGrid` ignores those names.
- A `*CollisionGrid` is a `collision.TileGrid`: `space.AddTiles(grid, collision.TileOptions{Category: wall})` gives colliders contacts and events with its solid cells ([collision.md](collision.md#tile-grids)).
- The grid is a copy (one byte per cell): it outlives the map's pointers, and `Set` changes only the grid. `NewCollisionGrid` is O(cells) and panics with `tilemap: NewCollisionGrid: ` for a layer that is not a tile layer of the map. Lookups are O(1) and do not allocate; `SolidIn` allocates only its iterator closure.

## Placement and coordinates

- A map spawned at `Pos` has its top-left corner there. Map pixels plus `Pos` are world units.
- A tile sits on the **bottom-left corner** of its cell (Tiled's anchor), shifted by the tile's `Offset`. A tile taller than the cell reaches up into the cells above, as in Tiled.
- A layer's `Offset` shifts it.
- **Parallax** shifts the layer by `(camera center − map position) × (1 − parallax)`, as in Tiled. `Camera.Pos` is the camera center; the previous tick's shift uses the camera's previous view, so interpolation stays smooth.
- An image layer's **`Scroll`** adds pixels per second times the clock of the [animated tiles](#animated-tiles), and the image repeats on that axis.
- Moving a layer entity's `Transform.Pos` moves the layer. `Transform.Rot` and `Scale` are ignored.

### Flips

The flip bits of a cell (`tilemap.FlipH`, `FlipV`, `FlipD`) become the item's rotation and mirroring about the tile's center, so a flipped tile stays in its cell. One deviation from Tiled: **a diagonal flip of a non-square tile rotates about its center**, while Tiled keeps the bottom-left corner. Square tiles look identical. The hexagonal 120° bit is ignored.

### Animated tiles

All cells with the same tile show the same frame, as in Tiled: `TilemapExtract` keeps one clock (the sum of the tick deltas since it started) and picks the frame from it.


## Spawning and draw order

`tilemap.Spawn(w, maps, h, opts)` creates one entity per **tile and image layer** that is not `DataOnly`, in draw order, with a `gfx.Transform` and a `tilemap.TileLayer{Map, Index, Layer, Hidden, Chunked, NoBackdrop, WorldAnchor, Tint, Shader, Params}`. The map must be Ready, otherwise `Spawn` returns an error and creates nothing. Deleting the entities is your job (`game.Engine.UnloadRoom` does it for the rooms it loaded).

- `TileLayer.NoBackdrop` and `WorldAnchor` are for several maps side by side. A **backdrop** (`Layer.Backdrop()`) is an image layer that repeats or scrolls, or any layer with a parallax other than 1: it draws outside its map. `NoBackdrop` skips such a layer, so that only one map draws its sky. `WorldAnchor` counts the copies of a repeating image from the world's origin instead of the map's corner, on the axes it repeats along, so the pattern runs on unbroken from one map to the next. Both are off after `Spawn`.
- A layer that is not visible spawns with `Hidden: true`. Toggling `TileLayer.Hidden` at run time is a field write, as for `gfx.Sprite`.
- `TileLayer.Tint` is the layer's tint with its opacity folded into the alpha.
- `TileLayer.Shader` and `Params` come from the layer's `Shader` and `Params` (`shader` and `shaderParams` in the [world](worlds.md#layers)). A layer in chunks runs its shader on each chunk, not on each tile, see [shaders](shaders.md#tile-layers). When the map is hot-reloaded, a layer made by `Spawn` takes the new layer's `Shader`, `Params` and `Chunked`, except a field game code has written since (it is compared with the value `Spawn` copied in); [hot reload](shaders.md#hot-reload).
- The default render layer is `opts.BaseLayer + drawIndex`, where `drawIndex` counts drawable layers bottom to top from 0 (`DataOnly` layers not counted). `LoadRoom` ignores it: the bands of the [layer table](worlds.md#the-layer-table) decide.
- `opts.LayerFor(m, layer, drawIndex) (renderLayer, spawn)` overrides both: skip a layer or put it anywhere. `LoadRoom` ignores it too.
- `TileLayer.Chunked` is on for a tile layer unless the world's layer has `"chunked": false`: see [Chunk pre-rendering](#chunk-pre-rendering).

`TilemapExtract` pushes one `render.Item` per non-empty, visible cell, row by row, with `SortY` at the bottom of the cell. It runs **before** `SpriteExtract`, so in a layer without Y-sorting tiles draw under the sprites of the same layer. In a `YSort` layer, tiles and sprites sort by their bottom edge: a hero whose pivot is at the feet walks behind a wall tile whose cell is lower on screen. Tiles of one tileset share a texture, so they batch. Maps that are loading or failed draw nothing; a tile whose sprite is not ready draws the sprite placeholder, and so does a [missing tile](#missing-tilesets-and-images).

Culling uses the camera bounds, widened by the largest distance any tile of the map reaches outside its cell (tall tiles, offsets), so oversized tiles at the edge do not pop.

## Missing tilesets and images

A map never fails because a tileset or an image it uses is missing.
A tileset that fails to load (a missing or broken `*.tsj`/`*.tsx` file), or whose image fails, still gives the map its tiles, as **placeholder tiles**:

- A placeholder tile has `Tile.Placeholder` set and a zero `Sprite`. `Map.Tile` returns it like any tile, so cells that use it are valid. It draws the sprite placeholder scaled to fill one map cell, and has no shapes, so it does not collide.
- A tileset whose **image** failed keeps the rest of what its file says: every tile is a placeholder, with its shapes, class, properties and animation. Collision still works. For an image collection, only the tiles whose image failed are placeholders.
- A **tileset that failed to load** has no tile list. A world gets one placeholder for each id up to the highest id any cell of any room uses from it, so tile numbering is the same in every room.
- A missing **image layer** picture draws nothing, and a missing layer **shader** draws the layer without it.
- The missing file's own load error is the report (`OnAssetError`, `Room.Err`, which lists the failed assets a room holds); the map and the room report nothing more.
- When the file is restored and loads again (hot reload or `Server.Changed`), the map is finished again, as when a dependency changes: same handles, `Version` + 1, the real tiles in place of the placeholders.

Check `Tile.Placeholder` to tell a stand-in from a tile.

## Chunk pre-rendering

A tile layer draws in **chunks**: it is cut into squares of 16x16 cells, the static tiles of a chunk are painted into one image the first time the chunk is visible, and from then on the chunk is **one** `render.KindCanvas` item. Tile by tile, a layer queues one item per visible tile, and every item costs its extract, sort and draw work on the CPU. In the benchmark's room that is 24 items instead of 1,398 and a frame about 6x cheaper, or about 28x with a shader on the ground (see [Costs](#costs)).

Chunks are on for every tile layer, in the game and in the editor. Turn them off for one layer in the [world](worlds.md#layers), for a shader that works on each tile by itself, or in Go after spawning:

```json
{ "id": "crystals", "kind": "tiles", "tilesets": ["cave"], "shader": "fx/glint.kage", "chunked": false }
```

```go
ecs.GetComp[tilemap.TileLayer](w, layer).Chunked = false
```

- **Same picture.** A chunk is painted with the renderer itself, tile by tile, with flips, tile offsets and tiles reaching outside their cell (the chunk image has a margin for them). At zoom 1 and other whole zooms a layer without a shader is pixel-identical to its tiles, at sub-pixel camera positions too (`TestSpawnedLayerMatchesTiles`, `-tags ebitentest`). At a fractional zoom or with a rotated camera, a chunk may pick another texel inside or at the edge of a tile. The layer's `Tint`, `Hidden`, parallax and the entity's `Transform` apply to the chunk items like to tiles.
- **Tile by tile.** A layer whose chunks would show another picture draws tile by tile by itself, whatever `Chunked` says. The engine looks at the tiles its cells use:

  | The layer has | Why not chunks |
  | --- | --- |
  | A tile scaled to the cell (`"tilerendersize": "grid"`) | A chunk is painted at map size, so a zoomed camera would show less detail than the tile has |
  | A tile that reaches out of its cell, and an animated tile | Animated tiles draw after their chunk, so they would cover tiles in front of them |
  | Tiles that reach out of their cells both sideways and up or down | They would overlap the next chunk in another order |
  | A tile that reaches out of its cell, and a translucent tint or an opacity below 1 | Overlapping tiles would blend once inside a chunk and twice at its edge |

  `Layer.PerTile(tint)` returns which of these applies. Keep such tiles on a layer of their own, so that the others keep their chunks.
- **Animated tiles** stay out of the chunk image and are queued one by one, after their chunk. Canvas items sort before the sprites of their render layer, so they stay under the animated tiles.
- **Also tile by tile:** in a render layer configured with `YSort` (a chunk has one `SortY`, its bottom, so its tiles could not sort against sprites), without a `*render.Canvases` resource, for a chunk whose tile sprites are still loading, and for chunks over the bake budget: at most 8 chunks are painted per tick, so a room start or a camera jump spreads the work over a few ticks instead of one long frame. Image layers ignore `Chunked`.
- **Shaders:** a layer shader is not baked into the chunk image; it runs on the chunk item (and the animated tiles) every frame.
- **Memory.** A chunk is 256x256 px with 16 px tiles (4 bytes per pixel, 256 KiB), fewer cells per chunk for tiles above 128 px. Chunks are made when first visible and freed after 120 ticks (2 s at 60 TPS) without being drawn, so memory follows what the camera saw recently, not the map size; `Canvases.Len()` and `Bytes()` report it. Freed images are kept for reuse (up to 16), so scrolling does not allocate an image per new chunk.
- **Static cells.** The engine has no API to change cells; a map reloaded by hot reload (directly, or because its tileset or texture changed) gets a new `Version`, and the chunks whose cells changed are painted again (every chunk when a tileset, a texture or the layer's size changed). Two entities that draw the same layer of the same map share its chunks.

## Costs

| | |
| --- | --- |
| Load | decode on a worker; `Finish` builds the layers and the tile table and checks every cell |
| Per tick | `TilemapExtract.Run`: proportional to the visible cells, or to the visible chunks of [chunked layers](#chunk-pre-rendering), 0 allocs (painting a new chunk allocates) |
| Memory | one dense `uint32` grid per tile layer, one `Tile` per tile id; 4 bytes per pixel of every chunk image painted in the last 120 ticks |

`BenchmarkTilemapExtract` measures `Run` alone; `BenchmarkTilemapFrame` (`-tags ebitentest`, needs a display) measures the CPU side of a frame: `Run`, `Queue.Sort` and `Renderer.Draw` onto 640x360. Scenes: `level` is a small room at zoom 3, `large` a 256x256 map with 4 full layers of 16 px tiles at zoom 1, `room` a 120x68 room with a full ground and three layers with fewer tiles at zoom 1, and `room-shader` the same with a shader on the ground. Measured on an Intel Xeon @ 2.10 GHz (4 cores), steady state, tile by tile and in chunks:

| Scene | Items | `Run` | Frame | Items in chunks | `Run` in chunks | Frame in chunks |
| --- | --- | --- | --- | --- | --- | --- |
| `level` | 672 | ≈ 12.5 µs | ≈ 97 µs | 12 | ≈ 0.65 µs | ≈ 17 µs |
| `large` | 3,840 | ≈ 71 µs | ≈ 509 µs | 32 | ≈ 0.9 µs | ≈ 36 µs |
| `room` | 1,398 | ≈ 27 µs | ≈ 210 µs | 24 | ≈ 0.8 µs | ≈ 34 µs |
| `room-shader` | 1,398 | ≈ 28 µs | ≈ 1,009 µs | 24 | ≈ 0.8 µs | ≈ 36 µs |

Medians of 3 runs; the frame numbers vary because the benchmark reads a pixel back between frames. In chunks a frame issues one draw call per chunk instead of one per tileset (or, with a shader, one per tile), which costs less than the items they replace.
