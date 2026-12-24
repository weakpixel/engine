package worldedit

// SetWorldBorders sets the world's "borders", the default every room
// inherits: worldfile.BordersOpen or worldfile.BordersClosed; "" removes it,
// which means closed. Any other value is an error and the text is unchanged.
func SetWorldBorders(doc []byte, borders string) ([]byte, error) {
	if _, err := open(doc); err != nil {
		return nil, err
	}
	if borders == "" {
		return done(remove(doc, "borders"))
	}
	return done(set(doc, borders, "borders"))
}

// SetRoomBorders sets the "borders" of room, which overrides the world's; ""
// removes it, so the room inherits. Errors are those of [SetWorldBorders],
// and an unknown room.
func SetRoomBorders(doc []byte, room, borders string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, err := w.room(room)
	if err != nil {
		return nil, err
	}
	if borders == "" {
		return done(remove(doc, "rooms", i, "borders"))
	}
	return done(set(doc, borders, "rooms", i, "borders"))
}
