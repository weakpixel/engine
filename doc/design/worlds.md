# Worlds and rooms

The only level format of the engine: one `*.world.json` per world, holding its layers, tilesets and rooms.
Format, API and errors are in the [worlds guide](../guide/engine/worlds.md).

## Why a format of our own

Tiled is a good tile painter but a poor home for Game Objects, draw order and rooms.
Draw order is a per-game numbering, and a Tiled `.world` is a list of files, not rooms.
A world document puts layers, rooms and objects in one place that the level editor owns and validates.

Rooms fill the engine's [tile model](tilemaps.md).
A room key `<file>.world.json#<room>` builds a `tilemap.Map`.
Drawing, chunks, culling, animated tiles, hot reload, the collision grid and the map queries read the model only.

## Decisions

- **One level format.** The engine used to load three: a GOD document (`*.level.json`), a Tiled map or world, and a native world. Each had its own loading path, pairing rules, editor stage and script API. Only the world stays: a level is a room, a menu is a room, and what lies over a room (a HUD, a pause menu) is a prefab. An old document is refused with a message that says so (`fileformat.ErrLevelDocument`); nothing converts it.
- **A room is `game.Room`.** It has the map, the objects and the asset scope of one room. The editor's prefab stage puts a prefab's objects in one too (`Engine.LoadDocument`), which then has no world, so every tool works on one type.
- **A Tiled map is previewed by conversion.** `worldmap/tiledimport` turns a `*.tmj` or `*.tmx` into the text of a world with one room, in memory, and the editor shows that world. The game links no map loader, the preview cannot drift from what a world draws, and what a world cannot hold becomes a warning. Tiled worlds (`*.world`) are not read.
- **Tiled tilesets (`.tsj`, `.tsx`) stay the tileset format.** They carry images, tile metadata, animation and collision shapes that `tilemap.Tileset` already loads. A native tileset format is a later decision.
- **One file per world; a room is never a file.** Rooms of a world share layers, tilesets and the editor's world view, and moving a room is one field edit. The cost is that one room's change rewrites the world file.
- **One text is decoded once, for every reader.** The `tilemap` and `worldmap` loaders, `game`, the level editor and `worldchange` read worlds through `internal/worlddocs`: a room load decodes only its own room, and an edit decodes it once. The last two documents are kept, by their text, so a changed file decodes again and no world has to be tracked. A decoded room is shared only while somebody uses it, because it is many times bigger than its text. What is shared is never modified: code that changes a `File` or a `Room` uses `worldfile.Decode`.
- **No nested map-layer groups.** Bands already organize content. Groups would add a third hierarchy next to bands and `Parent` that affects tiles but not objects, and `tilemap` flattens them to per-layer values anyway. Per-layer `offset`, `opacity`, `tint`, `parallax` and `visible` stay on the world's tile and image layers; groups can come back as a new `kind`.
- **Layers are defined once, on the world, each of one kind (`tiles`, `image`, `objects`); rooms only place content on them.** An earlier format had world layers for objects plus a list of map layers in each room that pointed into a world layer: two lists, two id spaces and two places for draw options, and a room could add a layer no other room had.
- **Why one list.** One list makes every room show the same layers, and a layer's settings (its tilesets, the parallax of a sky, collision) are set once. The price is accepted: tiles and images have no sublayers (the list order is the draw order), and a room cannot change a layer's draw options. A room's content is keyed by layer id, so a layer without an entry is simply empty there.
- **One tile size per world.** Every tile layer uses the world's `tileSize`, rooms sit on whole tiles, and a tileset's tiles fill exactly one cell ([rules](../guide/engine/worlds.md#the-tile-grid)).
  Larger tiles would cover their neighbors on the same layer and draw outside the pre-rendered chunks' fast path.
  The rules bind editors and `wpix assets check`, not the loader, so an older world keeps running.
  A tile size per layer is left for later: it needs a cell size per layer in the map, its chunks and the collision grid.
- **Several tilesets per tile layer.** A tile layer lists its tilesets, and a cell names its tileset (`set`) when it is not the first, so mixing terrains needs no layer per tileset and the common case stays a plain number. `tilemap.Map` holds several tilesets by first id.
- **A layer's kind never changes.** A room's content of one kind has no meaning for another; a host deletes the layer and adds another.
- **One flat `objects` list per room, with `layer` on the record.** Objects that draw nothing need no band, moving an object between bands is one field edit, and the room stays one GOD document and one reference scope. `layer` sits on the world record, not in GOD, so `god` is unchanged.
- **Image layers are part of the format.** Backgrounds need repeat and parallax, which sprites don't have and `tilemap` already draws.
- **One tile cell size per world.** `tilemap.Map` has one cell size; per-band cell sizes would touch the extract, chunks, culling and the collision grid. Per-layer object snap grids are editor data under `editor.layerGrids`.
- **Editor-only data lives under `editor`.** The runtime ignores the block, so editor settings never change game behavior.
- **Bands of 100 sublayers, at most 100 layers, world content in `[0, 9999]`.** A stride of 10 is too tight for prefab parts and hierarchy offsets. The Y-sort bitset and group ranges cost the same at any stride, and a fixed range leaves the rest of `int16` to the game.
- **An authored `Layer` on a root is a sublayer offset; relative children keep the hierarchy's rule.** Writing the band number onto every drawable would be overwritten by `hierarchy` every tick and would flatten a prefab's internal order. The resolution runs once at spawn, so there is no per-tick cost.
- **A screen layer is an objects layer with a flag**, not a kind and not a list of the game ([why](world-script.md#screen-layers)).
- **`prefab` knows no bands.** The engine hands it `Options.Place`, because `prefab` imports neither Ebiten nor `render`.
- **Collision categories by name, without a list.** Colliders, tile layers and scripts that use the same word mean the same category (`collision.CategoryFor`).
  A list in `game.json` or in the world would be a second place to keep: prefabs are shared by all worlds, so the worlds would have to agree anyway.
  The price is that a mistyped name is silent while the game runs, so `wpix assets check` warns about a name that a collider reacts to and nothing has.
- **"Category" and "ReactsTo", not "layer" and "mask".** A layer is where something is drawn; a mask is only clear to someone who thinks in bits, and files have none.
- **A tile can replace the category of its layer, but only on a layer that collides.** The layer stays the switch, so a tileset never makes a decoration layer solid.
- **One collision grid per category of a layer, not a category per cell.** `Enter` and `Exit` are sent once per grid, so with one grid a hero who walks from a wall tile onto a spike would get no event for the spike.
- **A tile with a category of its own and no shape collides as a whole,** because Studio cannot draw shapes and nobody marks a tile as water to have it ignored.
- **Old collision keys of a world are an error of loading, not of `worldfile.Decode`** (`worldfile.CheckCollision`), because a host also opens and edits worlds of games on older engines.
- **A duplicated layer never copies objects.**
  Object ids are unique in a room, and other objects and scripts refer to them, so a copy would need new ids that nothing points to.
- **Two visibility flags.** The file's `visible` and `Engine.SetWorldLayerVisible` are the game's flag, the editor's eye is its own (`render.HideEditor`), so hiding a layer while editing never changes the file or undoes what game code did. Both hide whole bands in `Queue.Sort`, which costs a bit per render layer instead of work per entity.
- **An effect starts in the file and changes in place.** Game code changes the options of a layer's group (`Engine.WorldLayerGroup`, `room.SetLayerParam`) and cannot give an effect to a layer without one, so the editor always shows what the code changes. A change lasts as visibility does, with the installed world. Scripts set one number at a time, because a list literal would allocate in every tick.
- **A room can have a whole effect of its own.** It goes over the world's field by field, so a dark cave writes one color, and a layer without an effect in the world can have one in a single room. Params belong to a shader, so a room's own shader never gets the world's.
- **The range of an effect is a field of the layer (`effectFrom`), not of the effect**, so rooms that change the effect cannot change the range, and it is checked once. A layer is in one range at most, and the text edits keep a range together.
- **The room wins, and each call says whose value it changes.** `SetLayerParam` always sets the world's value, so a day and night cycle need not know the dark rooms. `SetOwnLayerParam` sets what the active room shows and ends with the room. `Installed` keeps the three levels apart (world, room, code in the room) and writes the group only when what shows changes.
- **A layer that any room gives an effect always has its group**, which is off (`GroupOptions.Off`) where nothing shows. The range is then checked once, a room change allocates nothing, and the other rooms draw the layer directly. The rooms' shaders are dependencies of the World for the same reason: an effect is ready at the swap.
- **Effects ease by time across an open border**, from the moment the hero crosses, because a layer effect is one picture for the whole screen. Easing by the hero's place near the border would mix rooms at corners and mean nothing for a slide. Only numbers ease: an effect with a shader that comes or goes shows at once, since the engine cannot know which `params` make it invisible.
- **Glow belongs to the layer group** (`render.GroupOptions.Glow`), not to the post chain: layers in front cover it, and it comes and goes with worlds and rooms, while the passes of the chain are found by index and transitions own the last two.
- **The active room of the effects is a record of its own** (`game/room-effects.go`), not the camera's owner: `NoRoomCamera` must not turn effects off, and a room beside the active one must never take over.
- **Stop resets the installed world.** `Installed` keeps the file's start values, and `Engine.ResetWorldLayers` writes them back when Play stops in the level editor, without making the groups' images anew.
- **A reload updates the installed world in place, layer by layer.** `Installed.Update` compares each layer with the version before and touches only what differs, so an edit of a room does not take back what the game changed, and a group keeps its image. Other layer ids or another order wait for the next room, because the spawned entities carry the old band numbers.
- **A transition's target spawns complete.** `SpawnOptions.Complete` holds the spawn back until the assets are there, so spawn and swap share a tick. Deferring only the layers to the swap would leave two rooms of different worlds drawn over each other while a picture loads.
- **No standalone collision maps.** A `dataOnly` tile layer with `collisionCategory` is invisible collision terrain painted with the same tools as visible tiles: one grid concept instead of two.
- **Errors, not panics, for documents; panics for `LayerTable` misuse.** Documents are input, so every problem is collected with `errors.Join` and named by JSON path. An unknown layer id or out-of-range offset in game code is a programmer error and panics with `worldmap: `.
- **The engine owns the installed world.** One world's layers are installed in `Engine.Layers` and `Engine.Groups` at a time. Installing clears the previous world's Y-sort and removes its effect groups (`render.GroupConfig.Remove`). An effect that overlaps a game group fails the room before anything is added (`GroupConfig.Free`).
- **A world scope plus a room scope.** The world document, its tilesets and its mounted packs are shared by the loaded rooms of that world; each room's own assets go into the room's scope. Moving between rooms of one world reloads no tileset and mounts no pack.
- **Packages.** `worldmap/worldfile` decodes and validates with the standard library only, like `anim/animfile` and `tiled`. `worldmap` holds the `World` asset kind, `LayerTable` and `Install`. The name avoids `ecs.World` and `Engine.World()`. `tilemap` imports `worldmap/worldfile` to build room maps, and `tiled` for tilesets; `worldmap` imports `tilemap`; `game` imports `worldmap`.
- **Room exits name rooms, not files.** `RoomExit.Target` is a room id; `RoomExit.World` names another world.
- **A world starts empty and its script fills it:** [world-script.md](world-script.md).
- **Deleting a layer deletes its content.** `worldedit.DeleteLayer` removes every room's content of it (cells, a picture, or its objects), and every object attached to one of them through `Parent`, so that no object keeps a missing parent. The alternatives, moving the content to another layer or leaving it without a layer, would change what the world shows or keep data nobody can see. A rename rewrites every reference instead; the references are the `layer` of objects, the keys of the rooms' `layers`, `editor.defaultLayer` and the keys of `editor.layerGrids`.
- **The camera is a typed block, applied by the engine.** A `camera` block on the world and on each room sets the `camera.Settings` fields (mode, axes, zoom policy, blend), resolved field by field: the game's settings, the world, the room. Settings objects (components on a layerless object, the pattern other per-room values may use) were rejected for the camera: the engine can read a block without spawning anything, which loading a neighbor room will need, and the camera is the one setting that has a typed rig to apply it to.
- **`game` applies it when a room spawns, not the director.** `LoadRoom` alone, the editor's Play and the director then behave the same, and `room` needs no code. The director's `OnEnter` runs afterwards, so code keeps the last word. The base (the game's own settings) is captured before the first room and restored after the last, and a world reload applies again without a snap.
- **A zoom merges as one unit, and `blend` 0 is a value.** A mode and its value belong together, and a room must be able to turn the world's easing off.
- **Custom properties are plain values in a `props` object.** A world is written by hand, by tools and by agents, so `"dark": true` beats a list of name, type and value as Tiled writes it. The price: no color or file type. A color is a string with a getter, and the library's reference scan finds an asset key in any string of the document already.
- **Rooms inherit properties by name; layers have one set for the world.** The camera block set the precedent: a room states only what differs. A layer is the same in every room, so its properties are too.
- **A property never loads an asset.** Loading what a string happens to name would make every key a hidden dependency; the game decides when its music loads.
- **Document `version` is 0** and changes freely until the first release, like GOD and the editor protocol.

The level editor's world stage is in [editor-world.md](editor-world.md).

## Not built yet

- Writing a converted Tiled map to a world file; a native tileset format.
- Saving room state, a crossfade between rooms. Scrolling and sliding between rooms is built ([scenes.md](scenes.md#rooms)); open borders between worlds or on single sides of a room are not.
- A static camera's own anchor, camera zones inside a room, a per-room framing offset and dead-zone size; Studio's panel and MCP tools for the camera block; script bindings for the new rig fields.
