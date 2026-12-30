package worldchange

// Kind is one or more semantic impacts of a world change. A change can have
// several impacts: resizing a room can change its placement, geometry, tiles
// and objects in one edit.
type Kind uint32

const (
	// Metadata changes data that does not alter a spawned room map or its
	// objects, such as a name, the script, camera block, custom property or editor block.
	Metadata Kind = 1 << iota
	// LayerPresentation changes a layer's world/room effect.
	LayerPresentation
	// LayerBand changes the render-band state that spawned entities depend on,
	// such as visibility or Y-sort.
	LayerBand
	// LayerTopology changes layer ids, order or kind. Spawned entities use
	// layer bands, so this cannot be followed by an installed map in place.
	LayerTopology
	// RoomPlacement changes a room's world position.
	RoomPlacement
	// RoomGeometry changes the shape or settings of a room's spawned map,
	// including its size, image placement or non-tile layer structure.
	RoomGeometry
	// RoomTiles changes painted cells or the rectangle of a tile layer.
	RoomTiles
	// RoomObjects changes the room's object records or their order/layers.
	RoomObjects
	// RoomTopology means that a room was added or removed.
	RoomTopology
)

// RoomChange is the impact of a change on one room, keyed by its id in
// [Set.Rooms].
type RoomChange struct {
	Kind Kind
}

// Set is the semantic difference between two world documents.
//
// Kind describes changes applying to the world as a whole. Rooms contains an
// entry for every room whose own content or effective world settings changed.
// A room added or removed from the document is also represented there with
// [RoomTopology].
type Set struct {
	Kind  Kind
	Rooms map[string]RoomChange
}

// Has reports whether k contains every bit in want.
func (k Kind) Has(want Kind) bool { return k&want == want }

// Changed reports whether the set contains any semantic change.
func (s Set) Changed() bool { return s.Kind != 0 || len(s.Rooms) != 0 }
