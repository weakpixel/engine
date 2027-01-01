# Collision

Package `collision` (`github.com/weakpixel/engine/runtime/collision`) finds overlapping colliders every tick, sends `Enter` and `Exit` events and answers point, rect and ray queries, also against tile grids. It detects only: nothing is moved. It is headless (`ecs`, `ecs/system`, `gfx` and the standard library) and opt-in: `game` never adds it.

```go
var (
	Player = collision.Category(1) // name the categories once
	Pickup = collision.Category(3)
	Wall   = collision.Category(4)
)

sys := collision.NewSystem(e.World(), collision.Config{})
e.AddRunner(game.StageSimulate, "mover", mover)
e.AddRunner(game.StageSimulate, "collision", game.Wrap(sys))
e.AddRunner(game.StageSimulate, "pickups", pickups) // after the moves, before the readers

hero := e.World().NewEntity(gfx.Transform{Pos: start},
	collision.Collider{Size: gfx.Vec2{X: 8, Y: 13}, Offset: gfx.Vec2{X: -4, Y: -13},
		Category: Player, ReactsTo: collision.CategoriesOf(Wall, Pickup)})
coin := e.World().NewEntity(gfx.Transform{Pos: p}, collision.Collider{Size: gfx.Vec2{X: 8, Y: 8}, Category: Pickup})

// In the pickup system (reader created once, in Init):
for ev := range enters.Read() { // *system.EventReader[collision.Enter]
	if ecs.HasComp[Coin](w, ev.Other) { ... }
}
```

## Collider

`Collider` is a Game Object component, so worlds and prefabs carry it and the inspector edits it. An entity collides when it has a `gfx.Transform` and a `Collider`.

| Field | Meaning |
| --- | --- |
| `Shape` | `ShapeRect` (0), `ShapeCircle` (1), `ShapeAnimBody` (2), or a custom kind from `ShapeCustom` (128) on. GOD names the three built-in choices for the inspector, while custom numeric kinds remain valid |
| `Offset` | added to `Transform.Pos`: the top-left corner of a rect, the center of a circle |
| `Size` | width and height of a rect, the radius (in `X`) of a circle |
| `Category` | what the collider is, a set of [categories](#category-and-reactsto-who-reacts): `["player"]` in files. Left out it is `default` |
| `ReactsTo` | the categories it reacts to: `["wall", "gem"]` in files. Left out it reacts to nothing (a coin, a wall) |
| `Static` | never moves on its own; see [Static colliders](#static-colliders) |
| `Sensor` | for physics: report contacts, never push. Detection treats every collider the same |
| `OneWay` | for physics: block from one side only, `OneWayNone` (0), `OneWayUp`, `OneWayDown`, `OneWayLeft`, `OneWayRight`. The name is the blocking face: `OneWayUp` is a platform you jump through from below |

Shapes are axis-aligned. `Transform.Scale` scales `Offset` and `Size` (zero is (1, 1); a negative scale mirrors, as `gfx.Box.World` does; a circle uses `|Scale.X|`). `Transform.Rot` is ignored.

### The collider from the animation body

`ShapeAnimBody` takes its box from the `body` of the entity's [`*.anim.json`](animation.md#animation-definition-animjson): `animbody.System` (package `anim/animbody`; add it to the simulate stage before `collision.System`) writes the union of the `body` rects into `Offset` and `Size` (the hero's `{"x": -4, "y": -13, "w": 8, "h": 13}` gives Offset (-4, -13), Size (8, 13)) from the current clip, `Clip.Body`, when they differ. It never uses the per-frame boxes: a roll's `hurt` shapes do not change the collider, and neither does `Sprite.FlipX`, so author a symmetric body or use an explicit rect. The collider is skipped while `Size` is zero (the clip is not loaded yet; the first `animbody.System` run after it loads fills it). Explicit rects stay the default because the solid box (the feet, top-down) and the hurt box (the whole sprite) usually differ.

## Category and ReactsTo: who reacts

**`Category` is what I am, `ReactsTo` is what I react to.** A collider *detects* another when its `ReactsTo` has a category of the other: `a.Detects(&b)` is `a.ReactsTo.Any(b.CategoryOrDefault())`. A pair is tested when either side detects the other, and **each detecting side gets its own event, with itself as `Self`**:

| Case | Colliders | Events |
| --- | --- | --- |
| Coin | player: `Category: Player, ReactsTo: CategoriesOf(Wall, Pickup)`; coin: `Category: Pickup` | one, `Self` = player, `Other` = coin |
| Bullet | bullet: `Category: Bullet, ReactsTo: Enemy`; enemy: `Category: Enemy, ReactsTo: Bullet` | two: `{Self: bullet, Other: enemy}` and `{Self: enemy, Other: bullet}`, so a bullet system and a damage system each see the pair from their side |
| Trigger zone | zone: `Category: Zone, ReactsTo: Player` | one, `Self` = zone; the player's `ReactsTo` need not know zones |

Physics follows the same rule: a body is pushed out of another only when its own `ReactsTo` has a category of the other (a ghost drops `Wall` from it).

Other engines call this a collision *layer* and *mask*. Here a layer is where something is [drawn](worlds.md#layers), and a collider's category has nothing to do with that.

### Names

Files and scripts use names. **A name needs no list:** colliders, the [tile layers of a world](worlds.md#layers), their tiles and `collision.Category("wall")` in a script that use the same word mean the same category, in every world of the game.

```json
"Collider": { "Size": { "X": 8, "Y": 8 }, "Category": ["gem"], "ReactsTo": ["player"] }
```

Both fields are lists, because a collider can be several things (`["enemy", "flying"]`). The order does not matter. A mistyped name is a category that nothing has, so the collider just never reacts; `wpix assets check` warns about a name in `ReactsTo` that no collider, tile layer, tile or script uses. A game has at most 32 categories, `default` included; a file that needs another one does not load, and the error lists the names in use.

At run time a set is a `uint32` bitmask (`collision.Categories`). A name gets a free number, from 31 down, when it is first used, so the numbers change from run to run: never save one. Go code that wants constants names them **before anything is loaded**:

```go
collision.NameCategories(map[collision.Categories]string{Player: "player", Wall: "wall"})
```

| API | Does |
| --- | --- |
| `Category(n)` | the single category `n`, 0..31; `DefaultCategory` is `Category(0)`, named `default`, also `NoCategories`, `AllCategories` |
| `CategoriesOf(cs...)` | the union |
| `c.Has(o)`, `c.Any(o)` | every category of `o` is in `c`; at least one is |
| `c.With(o)`, `c.Without(o)`, `c.IsEmpty()` | add, remove, empty |
| `c.String()` | `"player\|3"`: names, or numbers of categories without one |
| `NameCategories(map)` | names the constants of Go code, at startup. Constants above the ones you name can meet a number that a name of a file gets, so name all you use |
| `CategoryFor(name)` | the category of that name, a new one for a new name; an error for an empty name and for the 33rd. It scans the 32 names, so look a name up once |
| `CategoryNamed(name)` | the same without adding: false for a name nobody used |
| `CategoryNames()` | the names in use, sorted |
| `collider.Detects(&o)`, `collider.DetectedBy(&o)`, `collider.CategoryOrDefault()` | the rule above, and the default of a zero `Category` |

`Categories` is a list of names in JSON (its `MarshalJSON`); writing a category without a name is an error.

For rules that categories cannot express (a bullet ignores its shooter), set `Config.Filter func(self, other ecs.Entity) bool`. It is called per detecting side after the `ReactsTo` test; false drops that side. It is not called for tile grids.

## Events and contacts

| Type | Sent when |
| --- | --- |
| `Enter{Contact}` | `Self` starts detecting `Other` (one per side and pair; one per collider and tile grid, however many cells touch). The contact is the pair's first this tick |
| `Stay{Contact}` | only with `Config.Stay`: every run in which `Self` still detects `Other`, after the run of the `Enter` (one per side and pair, one per collider and tile grid) |
| `Exit{Self, Other, Tiles}` | `Self` stops detecting `Other`: they no longer overlap, `ReactsTo` or the filter no longer accepts the pair, the tile grid was removed, or either entity was deleted or lost its `Collider` (then the entity is stale: check `World.IsAlive`) |

Events go through `system.EventsOf[collision.Enter]`, `[collision.Stay]` and `[collision.Exit]` with the usual lifetime: readable until the end of the next tick, once per reader ([events](https://github.com/weakpixel/ecs/blob/main/doc/api-systems.md#events)). Shapes that only touch along an edge do not overlap.

By default there is no `Stay` event: "still touching" is `SpaceOf(w).Contacts(e)`, the contacts in which `e` is `Self` in the last run, sorted by `Other` and cell. A hazard that hurts every tick reads that, and pairs that stay in contact (a hero on a floor, a crowd) cost no events. Set `Config.Stay` to get a `Stay` event per pair per tick instead, when a system would rather read one event stream.

| `Contact` field | |
| --- | --- |
| `Self`, `Other` | the detecting and the detected entity; `Other` is zero for a tile |
| `Normal` | unit vector from `Self` out of `Other`: the direction to push `Self` (up when `Self` stands in a floor) |
| `Depth` | penetration along `Normal`, >= 0 |
| `Tiles`, `Cell` | the grid and the solid cell, for a tile contact |

`Contacts` and `AllContacts` return slices owned by the `Space`, valid until the next run; do not change them.

## The Space and the System

`collision.SpaceOf(w)` returns the World's `Space` resource (created on first use), shared by game systems, physics and the debug overlay. `NewSystem(w, cfg)` configures it and returns the `System` (a `system.Runner`; add it to an Engine stage with `game.Wrap`) that updates it: place it where the tick's moves are done, usually at the end of `StageSimulate`. Readers that run after it see its events in the same tick.

| `Config` field | Default | |
| --- | --- | --- |
| `CellSize` | 64 | cell size of the default grids, in world units. About twice a typical collider is good. `Raycast` also walks the broad phase in steps of this length |
| `Broadphase`, `StaticBroadphase` | a `Grid` | replace the broad phase of the dynamic or the static colliders |
| `Filter` | nil (accept) | see [above](#category-and-reactsto-who-reacts) |
| `Stay` | false | also send a `Stay` event per pair per tick that stays in contact ([events](#events-and-contacts)) |

Queries and `Contacts` read the state of the last run: a collider spawned or moved this tick counts from the next run on.

`System.Run` is `Detect` (place the colliders, find the contacts) followed by `Publish` (send the events). Package physics calls `Detect` once per substep and `Publish` once per tick, so events stay once per tick and report the last `Detect`'s contacts.

### Static colliders

`Static` colliders live in their own broad phase, rebuilt only when one of them is added, removed or changed. The System does not read the statics every tick: it reads them again only when the World's structure changed since the last read (an entity created or deleted, a component added or removed, see `ecs.World.Revision`) or after `Space.StaticsChanged()`, and then compares them with the last read, so an unrelated spawn rebuilds nothing.

A static collider that is moved or changed in place (its `Transform` or `Collider` written through `GetComp`, `SetComp` of a component it already has, a tween) needs a call to `Space.StaticsChanged()`; without it the old shape stays in the static grid until the next structural change. One call after a batch of writes is enough, and the level editor makes it after every edit. A collider that moves every tick, such as a sliding door, a hierarchy child of a moving parent or a tweened platform, belongs on a dynamic or kinematic collider instead (leave `Static` false). Static pairs (static vs static) are never tested, and statics are not tested against tile grids.

```go
door := ecs.GetComp[gfx.Transform](w, doorEntity)
door.Pos.Y -= 32 // the door opens
collision.SpaceOf(w).StaticsChanged()
```

## Tile grids

A `TileGrid` is a grid of solid cells: `*tilemap.CollisionGrid` is one ([collision grid](tilemaps.md#collision-grid)).

```go
walls := tilemap.NewCollisionGrid(m, wallLayer)
space.AddTiles(walls, collision.TileOptions{Category: Wall})
space.AddTiles(platforms, collision.TileOptions{Category: Wall, OneWay: collision.OneWayUp})
space.RemoveTiles(walls) // its pairs end with an Exit on the next run
```

- A grid has one category (`TileOptions.Category`, zero is `DefaultCategory`). Walls and water that differ are two grids: a [world](worlds.md#layers) makes one per category of a tile layer (`tilemap.NewCategoryGrids`), code can also build them from two layers. Grids never detect.
- Colliders whose `ReactsTo` has the grid's category get one contact per overlapped solid cell and one `Enter`/`Exit` per grid, so walking along a floor does not flood the queue.
- All positions are world positions. Cell (0, 0) starts at `CellRect(0, 0).Min`, which is world (0, 0) unless the grid is placed elsewhere: build a `*tilemap.CollisionGrid` with `NewCollisionGridAt(origin, m)` (or move it with `SetWorldOrigin`) and a map spawned at `Pos` (-320, 64) collides, queries and raycasts where it draws.
- A plain `TileGrid` counts a solid cell as a full box, also a `CollisionPartial` one. A `ShapedTileGrid` (`Partial(cx, cy)` and `Shapes(cx, cy) []TileShape`, which `*tilemap.CollisionGrid` is) is tested against the exact shapes of its partial cells: rectangles, circles and convex polygons in world units. A box or circle collider touching only the empty part of a cell gets no contact; one touching a shape gets one contact per cell, the deepest, with the shape's normal (a polygon edge gives a diagonal normal). Other collider kinds see full boxes. A `Raycast` passes through the empty part of a partial cell and hits the shape.
- `TileOptions.FullCells` (per grid) and `Config.FullTileCells` (every grid of the Space) turn the exact shapes off: partial cells are full boxes again. [Physics](physics.md) sets `FullTileCells`, so bodies and `MoveAndSlide` treat partial cells as full boxes; slopes are not built.
- The grid is read every run, so cells changed with `Set` count from the next run on.

## Queries

```go
for e := range space.QueryPoint(p, collision.AllCategories) { ... }
for e := range space.QueryRect(r, Enemy) { ... }
if hit, ok := space.Raycast(eye, target, Wall); ok { ... } // line of sight
if !space.Overlaps(r, Wall, collision.OverlapOptions{Except: self}) { ... } // room to stand
```

| Method | Returns |
| --- | --- |
| `QueryPoint(p, categories)` | colliders of one of `categories` that contain `p` (as `gfx.Rect.Contains` for boxes, the open disc for circles) |
| `QueryRect(r, categories)` | colliders of one of `categories` that overlap `r` (touching is not enough) |
| `Overlaps(r, categories, opts)` | whether a collider or a solid tile of one of `categories` overlaps `r` (touching is not enough, and an empty `r` overlaps nothing) |
| `Raycast(from, to, categories)` | the nearest `RayHit` of the segment with a collider or a solid tile cell of one of `categories` |
| `QueryShapes(r, categories)` | the placed `*Shape`s of one of `categories` whose bounds overlap `r` (valid until the next run): what a custom mover tests itself against |
| `TileGrids()` | every tile grid with its `TileOptions`, in the order added |

`Overlaps` and `Raycast` see tiles. The other queries yield entities, and a tile is none; which cells are in an area is a lookup of the grid (`CollisionGrid.SolidIn`).

`OverlapOptions` say what `Overlaps` leaves out, and the zero value leaves out nothing: `Except` is one entity that does not count, such as the one that asks, `SkipTiles` counts only colliders and `SkipEntities` only tiles. `Overlaps` stops at the first hit, tests a partial cell by its shapes, and counts a one-way tile like any other.

Custom shapes count by their bounds. `RayHit` has `Entity` (zero for a tile), `Tiles` and `Cell`, `Point`, `Normal` (of the face entered) and `Fraction` (0..1 along the segment). A ray that only grazes a shape (along an edge, through a corner) misses it; a ray along the line between two solid tiles is inside solid ground and hits them, also when the tiles belong to two grids (two rooms side by side, two categories of one layer); a ray that starts inside a shape hits it at `Fraction` 0 with a zero `Normal`. Queries may nest and do not allocate when ranged over directly.

## Replacing the broad and narrow phase

The broad phase is the `Broadphase` interface (`Reset`, `Insert(Proxy, gfx.Rect, category, reactsTo Categories)`, `Pairs(out []Pair) []Pair`, `Query(gfx.Rect, out []Proxy) []Proxy`); its methods append to caller-owned slices, so the `Space` calls them without allocating. `Pairs` may leave out pairs in which neither side reacts to the other, so colliders that ignore each other (a crowd of bullets) cost no narrow-phase work. `NewGrid(cellSize)` is the default: a uniform grid kept as a slice sorted by cell, rebuilt each tick without allocating; when the occupied cells fill a small rectangle it counting-sorts the entries and looks rows up in an offsets table instead of a binary search. A sweep-and-prune or a tree goes into `Config`. A `Grid` holds at most `MaxGridProxies` (2^24) proxies and clamps cells to ±2^19 per axis.

Custom shapes:

```go
const Diamond = collision.ShapeCustom
space.RegisterShape(Diamond, func(t *gfx.Transform, c *collision.Collider) gfx.Rect { ... })
space.RegisterPair(Diamond, collision.ShapeRect, func(self, other *collision.Shape) (gfx.Vec2, float32, bool) { ... })
```

`RegisterPair(a, b, fn)` also derives `(b, a)` by flipping the normal. `ShapeRect` stands for `ShapeAnimBody` and for tile cells. A `NarrowFunc` returns the normal from `self` out of `other`, the depth and whether they overlap. `Space.Shapes()` yields the placed shapes of the last run (`Shape` has the entity, kind, bounds, center, radius, layers and a copy of the collider). `ShapeOf(t, c)` places one collider like the Space does, without a run (the level editor draws colliders with it); it reports false for custom kinds.

## Debug overlay

While the engine's debug overlay is on, `extract.DebugExtract` outlines the colliders of the last run, colored by the collider's lowest category number (`collision.ColliderColor`; eight colors that repeat). Custom shapes draw as their bounds. `extract` does not import `collision`: `collision.SpaceOf` sets a `gfx.DebugOutlines` resource and `DebugExtract` draws what it yields.

## From scripts

The `collision` namespace has `Category(name)` (through `CategoryFor`), `Raycast`, `Overlaps`, `QueryPoint`, `QueryRect` and `Contacts`: [scripting](scripting.md#engine-namespaces).

## Panics

| Message | Cause |
| --- | --- |
| `collision: category <n> out of range 0..31` | `Category(n)` |
| `collision: NameCategories: <c> is not a single category` | a `NameCategories` key with zero or several categories |
| `collision: NameCategories: category <n>: the name is empty` | an empty name |
| `collision: NameCategories: "<name>" is category <n> already` | the name has another number: it was used before the call, or named twice |
| `collision: NameCategories: category <n> is "<name>" already` | the category has another name; category 0 is always `default` |
| `collision: Space already has a system` | a second `NewSystem` for one World |
| `collision: unknown shape kind <k>: register it with Space.RegisterShape` | a collider of a custom kind without `RegisterShape` |
| `collision: no narrow phase for shapes <a> and <b>` | two colliders whose kinds have no `RegisterPair` meet |
| `collision: shape kind <k> is built in` | `RegisterShape` with a kind below `ShapeCustom` |
| `collision: shapes <a> and <b> are built in` | `RegisterPair` with two built-in kinds |
| `collision: nil bounds`, `collision: nil narrow phase` | nil function |
| `collision: tile grid already added`, `collision: nil tile grid` | `AddTiles` |
| `collision: Grid proxy <id> out of range` | more than `MaxGridProxies` colliders in one `Grid` |

Kinds print as `rect`, `circle`, `anim-body`, `custom(<n>)`.

## Performance

`System.Run`, `Contacts`, `QueryRect`, `QueryPoint`, `Overlaps` and `Raycast` do not allocate once warm (`AllocsPerRun` tests). Measured on a Xeon 2.8 GHz (`go test -bench . ./runtime/collision/`), with moving colliders plus 10,000 static ones and a tile floor:

| Moving colliders | Spread over 4000x4000 | Clustered in 800x800 |
| --- | --- | --- |
| 1,000 | about 1.0 ms | about 7 ms |
| 10,000 | about 8.4 ms | about 98 ms (dense: most colliders overlap several others) |

The same benchmarks on a 4-core cloud box, before and after the grid, static-compare and contact-sort changes: 1,000 uniform 1.18 ms to 0.81 ms, 1,000 clustered 8.2 ms to 7.6 ms, 10,000 uniform 9.7 ms to 7.5 ms, 10,000 clustered 129 ms to 106 ms, and 5,000 bullets + 200 enemies + 10,000 statics 3.4 ms to 2.4 ms. The Xeon table above predates them.

On another 4-core cloud box, sorting contacts in buckets by Self, placing pairs by integer cells and reading statics only on a change took: 1,000 uniform 0.57 ms to 0.33 ms, 1,000 clustered 4.4 ms to 2.9 ms, 10,000 uniform 4.6 ms to 3.4 ms, 10,000 clustered 64 ms to 39 ms, the bullet scene 1.45 ms to 1.23 ms, and the same 5,000 bullets packed into 1000x1000 7.5 ms. Together with the earlier changes, 1,000 uniform runs about 2.5 times faster than before either. A game that spawns or deletes entities every tick reads its statics every tick and gets less of the static saving.

Exact tile shapes cost more than full boxes: 1,000 moving colliders over a 60x60 map of triangle cells took about 0.5 to 0.7 ms against 0.33 ms for the same cells as boxes, with no allocations (`BenchmarkTileShapes`, `bench/engine-tile-shapes.txt`).

A 5,600-unit diagonal `Raycast` through the 1,000 + 10,000 scene takes about 11 µs.

## Not built yet

Rotated shapes, polygons and capsules (possible as custom kinds), slopes in physics, per-frame hit and hurt boxes as colliders, continuous detection (fast objects can tunnel through thin colliders between ticks), named layers in the editor, editor gizmos for collider bounds. Moving and resolving bodies is the job of [physics](physics.md).
