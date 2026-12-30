# Screen layers in the room view

How the editor shows and edits what lies on a [screen layer](../guide/engine/screen-layers.md) of a world (`editor/screen-space.go`).

- **The objects lie inside the camera frame.**
  The frame shows one screen of the game, so an object in its top-left corner is where the player will see it, at the scale of the room around it.
  Drawing them on the edges of the editor's own view instead would show a layout that no game screen has.
- **Screen position and world point convert through the frame** (`screenView`): picking, bounds, dragging, drops and new objects all use the same conversion, and the document keeps logical screen pixels.
- **The host gives the size of the game's screen** (`editor.Config.Screen`), because the engine of an editor runs with the size of its view.
- **The entities are the game's.**
  They have `ScreenSpace`, and an extract of the editor draws their items into the frame in edit mode; Play draws them as the game does.
- **Moving an object to or from a screen layer keeps its numbers.**
  They mean another place then, and the editor cannot know which of the two the author wants.
- **What a world script spawns is not shown**, as for every script.
