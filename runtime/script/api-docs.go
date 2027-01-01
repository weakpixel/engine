package script

import (
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/tween"
)

// apiDocs are the docs of the names the script package registers by hand,
// for tools such as an editor's completion list (see [Symbols]); exported
// functions get theirs from their Go doc comment (bind.Func.Doc), the
// ebiten namespace at its registration. A member of a global is
// documented on its type: World.Query also documents world.Query.
// TestSymbolsAreDocumented fails for a name without a doc and for a doc
// of a name that is not registered, so the table cannot drift.
var apiDocs = map[string]string{
	// Values.
	"Vec2":              "A 2D vector of two floats: vec2(x, y) or Vec2{X: x, Y: y}, with + and - between vectors, * and / by a number, and unary -.",
	"Vec2.X":            "The horizontal component.",
	"Vec2.Y":            "The vertical component.",
	"Vec2.Len":          "Returns the length of the vector.",
	"Vec2.Norm":         "Returns the vector scaled to length 1, or the zero vector unchanged.",
	"Vec2.Dot":          "Returns the dot product with v.",
	"Vec2.Angle":        "Returns the angle of the vector in radians.",
	"Vec2.LenSq":        "Returns the squared length, which is cheaper than Len for comparing distances.",
	"Vec2.Dist":         "Returns the distance to the point v.",
	"Vec2.DistSq":       "Returns the squared distance to the point v.",
	"Vec2.AngleTo":      "Returns the signed angle in radians to the direction v.",
	"Vec2.Rotate":       "Returns the vector turned by a radians, clockwise on screen.",
	"Vec2.Perp":         "Returns the vector turned by 90 degrees, clockwise on screen.",
	"Vec2.WithLen":      "Returns the vector scaled to length l; the zero vector stays zero.",
	"Vec2.ClampLen":     "Returns the vector with its length limited to l.",
	"Vec2.Project":      "Returns the part of the vector that points along v.",
	"Vec2.Reflect":      "Returns the vector mirrored off a surface with the unit normal v.",
	"Vec2.Damp":         "Returns the point moved toward target, halving the gap every halfLife seconds; dt is the tick's seconds.",
	"Vec2.Approach":     "Returns the point moved toward target by at most step.",
	"Vec2.Abs":          "Returns the vector with both components made positive.",
	"Vec2.Min":          "Returns the smaller value of each component.",
	"Vec2.Max":          "Returns the larger value of each component.",
	"Vec2.Clamp":        "Returns the vector with each component limited to the range from lo to hi.",
	"Vec2.Floor":        "Returns the vector with both components rounded down.",
	"Vec2.Round":        "Returns the vector with both components rounded to the nearest whole number.",
	"Vec2.Snap":         "Returns the vector with each component rounded to the nearest multiple of step's.",
	"Vec2.IsZero":       "Reports whether both components are 0.",
	"vec2":              "Returns the vector x, y.",
	"Rect":              "A rectangle from Min (inside) to Max (outside): rect.XYWH(x, y, w, h), rect.Centered(c, size) or Rect{Min: a, Max: b}. Assigning it does not copy it: both names mean the same rectangle.",
	"Rect.Min":          "The corner with the smallest coordinates, inside the rectangle.",
	"Rect.Max":          "The corner with the largest coordinates, just outside the rectangle.",
	"Rect.W":            "Returns the width.",
	"Rect.H":            "Returns the height.",
	"Rect.Size":         "Returns the width and height as a Vec2.",
	"Rect.Center":       "Returns the middle point.",
	"Rect.Empty":        "Reports whether the rectangle has no area.",
	"Rect.Contains":     "Reports whether the point p lies inside (Min in, Max out).",
	"Rect.ContainsRect": "Reports whether r lies fully inside.",
	"Rect.Overlaps":     "Reports whether the two rectangles share an area; touching edges do not count.",
	"Rect.Intersect":    "Returns the area shared with r as a new Rect, the zero Rect when they do not overlap.",
	"Rect.Union":        "Returns the smallest Rect that holds both rectangles.",
	"Rect.Translate":    "Returns a new Rect moved by d.",
	"Rect.Grow":         "Returns a new Rect that is m larger on every side; a negative m shrinks it.",
	"Rect.GrowV":        "Returns a new Rect that is m.X larger left and right and m.Y larger above and below.",
	"Rect.ClampPoint":   "Returns the point p moved into the rectangle, unchanged when it is inside.",
	"Rect.Lerp":         "Returns the Rect the fraction t of the way to r.",
	"Color":             "A color: rgba(r, g, b, a) with channels 0..255, printed as #rrggbbaa.",
	"Color.R":           "The red channel, 0..255.",
	"Color.G":           "The green channel, 0..255.",
	"Color.B":           "The blue channel, 0..255.",
	"Color.A":           "The alpha channel, 0..255.",
	"rgba":              "Returns the color with the channels r, g, b and a, each 0..255.",
	"math.Pi":           "The ratio of a circle's circumference to its diameter.",
	"log.Print":         "Writes the values, separated by spaces, to the process log, after \"script: \".",

	// The world, entities, queries and resources.
	"Entity":               "An entity of the world. Its fields are its components (e.Transform), nil when it has none; assigning a component value adds or replaces it.",
	"world":                "The world of the running game: spawns, despawns and queries entities.",
	"World":                "The type of world.",
	"World.Spawn":          "Queues a new entity with the given components, owned by the calling system's scene, and returns it. It exists after the stage; until then its fields read as stale.",
	"World.Despawn":        "Queues deleting the entity; a dead entity is ignored.",
	"World.Remove":         "Queues removing the given component types (comp.Name) from the entity.",
	"World.Alive":          "Reports whether the value is a live entity; nil is not.",
	"World.Query":          "Returns the query over the entities that have every given component type, ranged as for e := range world.Query(comp.A, comp.B).",
	"Query":                "A query over entities, ranged as for e := range q.",
	"Query.With":           "Returns the query that also requires the given component types (at most 8).",
	"Query.Without":        "Returns the query that excludes entities having any of the given component types (at most 8).",
	"res":                  "The game's resources, read and written by field: res.Settings.Lives = 3.",
	"Resources":            "The type of res: one field per resource.",
	"Resources.ScriptData": "A dict shared by every script of the game.",

	// Component methods.
	"comp.Transform.Teleport": "Moves the entity to the position without blending from where it was: for a respawn, a door or the end of a climb. For normal movement assign Pos.",

	// Input.
	"input.Player":         "Returns player slot n, whose methods read actions by name: input.Player(0).JustPressed(\"jump\").",
	"input.Any":            "Returns the combined state of every player; it has no ConsumePress.",
	"Player":               "A player's input, as input.Player(n) and input.Any() return it. Its methods take the action's name.",
	"Player.Down":          "Reports whether the button action is down.",
	"Player.JustPressed":   "Reports whether the button action went down in this tick and the press was not consumed.",
	"Player.JustReleased":  "Reports whether the button action went up in this tick.",
	"Player.HeldTicks":     "Returns for how many ticks the button action has been down.",
	"Player.Strength":      "Returns the analog strength of the button action, 0..1.",
	"Player.PressedWithin": "Reports whether the button action went down in the last n ticks, this one included, and the press was not consumed.",
	"Player.ConsumePress":  "Uses up the buffered press of the button action, so PressedWithin and JustPressed report it once.",
	"Player.Axis":          "Returns the value of the axis action, -1..1.",
	"Player.Vec2":          "Returns the value of the 2D action as a Vec2.",

	// Tweens.
	"tween.To":            "Tweens the field (comp.Transform.Pos) of the entity to the value over the seconds and returns the Tween.",
	"tween.From":          "Tweens the field of the entity from the value to its current value over the seconds and returns the Tween.",
	"tween.Kill":          "Stops the tween where it is, without the end value or OnDone, and kills the rest of its sequence.",
	"tween.Complete":      "Writes the tween's end value and finishes it now: OnDone runs and the next tween of its sequence starts.",
	"tween.Pause":         "Pauses the tween; it keeps its place and its delay.",
	"tween.Resume":        "Resumes a paused tween.",
	"tween.KillEntity":    "Kills every tween of the entity.",
	"tween.Sequence":      "Runs the tweens one after another and returns the first.",
	"Tween":               "A running tween, as tween.To and tween.From return it. Its options return the tween, so they chain; on a finished or killed tween every call does nothing.",
	"Tween.Ease":          "Sets the easing curve, such as tween.OutBack; the default is tween.Linear.",
	"Tween.Delay":         "Waits the seconds before starting.",
	"Tween.Speed":         "Scales the tween's clock: 2 is twice as fast, 0 freezes it.",
	"Tween.Repeat":        "Runs the cycle n more times; negative repeats forever.",
	"Tween.Yoyo":          "Runs every second cycle backwards, with the ease mirrored.",
	"Tween.Unscaled":      "Runs on real time while the game's time scale slows down or stops.",
	"Tween.Relative":      "Makes the value an offset from the start value. Set it right after To or From.",
	"Tween.Additive":      "Writes the change per tick instead of the value, so tweens of one field add up. Set it right after To or From.",
	"Tween.DespawnOnDone": "Deletes the entity when the tween finishes.",
	"Tween.OnDone":        "Calls the script function when the tween finishes.",
	"Tween.Then":          "Holds the next tween until this one finishes.",
	"Tween.Running":       "Reports whether the tween has neither finished nor been killed.",
	"Ease":                "An easing curve for Tween.Ease, tween.Linear to tween.Step.",

	// Collision.
	"collision.QueryPoint":               "Returns the entities whose colliders contain the point and have one of the categories, ranged as for e := range ....",
	"collision.QueryRect":                "Returns the entities whose colliders overlap the rect and have one of the categories, ranged as for e := range ....",
	"camera.SetFollow":                   "Changes how the camera follows while the game runs: a dict with the names and units of the camera block of a world, such as dict{\"lookAhead\": dict{\"on\": true, \"distance\": 96}}. It goes over the settings of the game, the room and a camera zone; fields it leaves out stay as they are. Calls add up until camera.ResetFollow or the next world.",
	"collision.Overlaps":                 "Reports whether an entity's collider or a solid tile of one of the categories overlaps the rect. The options, which may be left out, say what does not count.",
	"collision.OverlapOpts":              "What collision.Overlaps leaves out; without fields, nothing.",
	"collision.OverlapOpts.Except":       "An entity that does not count, such as self.",
	"collision.OverlapOpts.SkipEntities": "Leaves out the entities, so that only tiles count.",
	"collision.OverlapOpts.SkipTiles":    "Leaves out the tiles, so that only entities count.",
	"collision.Contacts":                 "Returns what the entity touches, ranged as for other, normal := range ....",
	"Hits":                               "The results of a collision query, ranged in a for loop.",
	"Hits.Len":                           "Returns the number of results.",

	// Rooms.
	"room.Load":      "Loads the room id of the world document (\"\" is its default room) into the running script's scene and returns the Room, which spawns once its assets are ready. To move the game to another room, use room.GoToWorld instead.",
	"room.Unload":    "Unloads the room, one that room.Load returned.",
	"room.Current":   "Returns the current Room, nil before the first.",
	"room.At":        "Returns the loaded Room at the world position, nil for none.",
	"room.Of":        "Returns the Room the entity belongs to: the current one for the hero, the one it was placed in for an object, else the loaded one at its position; nil for none.",
	"room.Loaded":    "Returns the list of the loaded Rooms: the current one, and with open borders the ones around the view.",
	"room.TileAt":    "Returns the Tile at the world position on the tile layer of the loaded room there, nil for none.",
	"room.Prop":      "Returns the custom property of the current room, else its world's: a string, int, float or bool, or nil for none.",
	"room.WorldProp": "Returns the custom property of the current room's world, or nil for none.",
	"room.LayerProp": "Returns the custom property of the world layer, or nil for none.",
	"Room":           "A room, as room.Load and room.Current return it. Two Rooms are equal when they are the same loaded room. After it was unloaded, also by the pop of its scene, it reads as not loaded and its methods return nil.",
	"Room.Done":      "Reports whether every asset of the room is ready or failed.",
	"Room.Spawned":   "Reports whether the room's entities have spawned.",
	"Room.Bounds":    "Returns the room's rectangle in the world as a Rect.",
	"Room.World":     "Returns the key of the room's world.",
	"Room.ID":        "Returns the room's id in its world, empty for a default room that has not spawned.",
	"Room.Path":      "Returns the world key and room id the room was loaded by.",
	"Room.Err":       "Returns why the room failed, empty when it did not.",
	"Room.Loaded":    "Reports whether the room is still loaded.",
	"Room.TileAt":    "Returns the Tile at the world position on the tile layer, nil for none.",
	"Room.Prop":      "Returns the custom property of the room, else its world's: a string, int, float or bool, or nil for none.",
	"Room.WorldProp": "Returns the custom property of the room's world, or nil for none.",
	"Room.LayerProp": "Returns the custom property of the world layer, or nil for none.",
	"Tile":           "A tile of a tileset, as room.TileAt returns it.",
	"Tile.Class":     "The tile's class.",
	"Tile.Prop":      "Returns the tile's custom property: a number, string, bool or Color, or nil when the tile does not have it.",

	// Speech event kinds, compared with the kind of a behavior's Speech(self, kind, line).
	"speech.Started":          "A line of Say began.",
	"speech.Completed":        "A line of Say played to its end.",
	"speech.Skipped":          "Skip ended a line of Say.",
	"speech.Stopped":          "Stop, a new Say, the deletion of the entity or the loss of its speaker ended a line of Say.",
	"speech.LineStarted":      "A line of a dialogue box began to speak.",
	"speech.LineDone":         "A line of a dialogue box completed or was skipped by Next.",
	"speech.DialogueFinished": "A dialogue box's last line gave way, or Play found nothing to play.",
}

// addDocs gives env the docs of [apiDocs], of the asset handle types and
// of the easing constants.
func addDocs(env *goscript.Env) {
	for name, doc := range apiDocs {
		env.Doc(name, doc)
	}
	for _, h := range handleTypes {
		env.Doc(h.Type.Name, "A handle of a loaded "+h.Kind+" asset; nil when empty. A parameter of this type also takes the asset's key.")
	}
	for e := tween.Linear; e.String() != "invalid"; e++ {
		env.Doc("tween."+e.String(), "The "+e.String()+" easing curve, for Tween.Ease.")
	}
}
