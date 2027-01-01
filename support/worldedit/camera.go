package worldedit

import "github.com/weakpixel/engine/formats/worldfile"

// SetWorldCamera sets the world's camera block, the default every room
// inherits (see worlds.md); it replaces the whole block. A nil block, or
// one that sets nothing, removes it. The block must validate: an unknown
// mode, axes or zoom mode, a fixed zoom without a positive value or a
// negative blend is an error and the text is unchanged.
func SetWorldCamera(doc []byte, c *worldfile.Camera) ([]byte, error) {
	if _, err := open(doc); err != nil {
		return nil, err
	}
	if c.IsZero() {
		return done(remove(doc, "camera"))
	}
	return done(set(doc, c, "camera"))
}

// SetRoomCamera sets the camera block of room, which overrides the world's
// block field by field; it replaces the room's whole block. A nil block, or
// one that sets nothing, removes it. Errors are those of [SetWorldCamera],
// and an unknown room.
func SetRoomCamera(doc []byte, room string, c *worldfile.Camera) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, err := w.room(room)
	if err != nil {
		return nil, err
	}
	if c.IsZero() {
		return done(remove(doc, "rooms", i, "camera"))
	}
	return done(set(doc, c, "rooms", i, "camera"))
}

// SetRoomCameraAnchor sets where the static camera of room stands, in pixels
// from the room's top-left corner, and leaves the rest of the room's camera
// block alone; nil takes it back to the room's center. Errors are those of
// [SetRoomCamera].
func SetRoomCameraAnchor(doc []byte, room string, at *worldfile.Vec) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, _, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	c := r.Camera.Merge(nil)
	c.Anchor = at
	return SetRoomCamera(doc, room, &c)
}
