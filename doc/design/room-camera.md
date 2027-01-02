# The camera of worlds and rooms

How a world, a room, a camera zone and a script say what the follow camera does, and why it is built this way.
The fields and the behavior are in the [camera guide](../guide/engine/camera.md) and the [worlds guide](../guide/engine/worlds.md#camera).

## Decisions

- **The camera is a typed block, applied by the engine.** A `camera` block on the world and on each room sets the `camera.Settings` fields (mode, axes, zoom policy, blend), resolved field by field: the game's settings, the world, the room.
  Settings objects (components on a layerless object, the pattern other per-room values may use) were rejected for the camera: the engine can read a block without spawning anything, which loading a neighbor room will need, and the camera is the one setting that has a typed rig to apply it to.
- **`game` applies it when a room spawns, not the director.** `LoadRoom` alone, the editor's Play and the director then behave the same, and `room` needs no code.
  The director's `OnEnter` runs afterwards, so code keeps the last word.
  The base (the game's own settings) is captured before the first room and restored after the last, and a world reload applies again without a snap.
- **A zoom merges as one unit, and `blend` 0 is a value.** A mode and its value belong together, and a room must be able to turn the world's easing off.
- **A camera zone is an object, not a list in the room's camera block.**
  Placing, resizing, copying, undo and the Inspector work as for every object, and a script can move a zone.
  The block is not an object because the engine must read it before the room spawns; a zone matters only once the hero is there.
- **The engine applies zones, not the director** (`game/camera-zone.go`), so a room loaded alone and Play in the editor behave the same.
  A zone belongs to the room its center is in, which needs no record of which room spawned it and works for a zone a script spawned.
- **A zone has every setting of the room's camera block that is about a place,** as flat fields, so the Inspector and scripts treat them like other component fields.
  An empty field inherits: 0 for a number, and for a stage the empty value next to `on` and `off`, because a `bool` could not say "as in the room".
  `blend` and the teleport distance stay with the room: entering has its own `Time`, and a teleport is about the target.
- **The fixed texts of a zone are string enums** (`x-values` in the GOD schema), so an editor offers them as a choice without a list of its own.
- **The camera glides into a zone** (`Rig.Glide`) instead of easing by `blend`, because the follow modes ease in different ways and the zoom has to arrive with the position.
  A snap or a slide that waits for the same tick wins.
- **Code hears of the camera's zone, not of an area.**
  The lookup and the events give the outcome of the pick, so a game need not repeat the priority and the edge.
  They compare the zone's entity once per tick, after the pick: entering a room takes the zone back for a moment, and that is no change.
  Behaviors compare the lookup instead of reading the events, for the reason `RoomEnter` does ([script-engine-api.md](script-engine-api.md)).
- **Camera settings have one order:** the game, the world, the room, the zone, the script (`SetCameraFollow`).
  The script's layer is a partial camera block, so a dash takes its change back without knowing what was there.
  It ends with the world, like the other things game code changes.
- **Only a room has a static camera's anchor,** because the rooms of a world differ in size.
  A resize of the room's left or top edge keeps it in place in the world.

## In the level editor

The room view draws a frame for what one game screen shows in the open room: the screen's logical size divided by the zoom the room's camera settings ask for, centered on the room.
A fixed or fitting zoom shows how much of the room the game will show, a static camera shows where it will sit (with a cross at its center), and for a following camera the frame is the size of the view, not its place.
The cross can be dragged (`Session.SetRoomCameraDrag`), as far as the view stays inside the room, because the game would not show the camera further out.
A camera zone is outlined with the knobs of a collider, and the selected one shows the frame of one game screen in its middle.
It has an icon and no debug shape: a debug shape is picked by its whole area, and a zone is large and would take the clicks meant for what is in it.
Without a zoom policy the frame uses the game camera's zoom, saved while the editor camera is in use.
The frame is also the screen of [screen layers](editor-screen-layers.md).
The block is read from the last applied text (the room's block merged over the world's) and the base from `Engine.CameraBase`, so editing the block in the host moves the frame with the text, and the frame is a pure function of both (`cameraFrame`).
It has no text label: the mode is visible only through the cross, and the settings are the host's to show.

Play applies the open room's camera settings explicitly (`Engine.ApplyRoomCamera`), because the overview loads every room and the engine's own rule, the last room that spawned, would pick another one.
Every other room spawns with `KeepEffects`, so only the open room shows its own effects, the overview shows the world's, and an edit that spawns the open room again never hands over to a neighbor.
Stop applies the open room's values again (`Engine.ApplyRoomEffects`).
Stop gives the editor camera back (position and zoom), which also undoes what a zoom policy wrote during Play.
Editing is a direct text edit by the host (`worldedit.SetWorldCamera`, `SetRoomCamera`), with no protocol message, except for the drag of the cross (`roomCamera`).
