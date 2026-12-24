package game

import "github.com/weakpixel/engine/worldmap/worldfile"

// Props returns the room's custom properties: its world's with the room's own
// over them, name by name. WorldProps has the world's alone.
//
// Like [Room.WorldProps] and [Room.LayerProps] it is empty until
// [Room.Spawned] and for a document, follows a hot reload of the world, and
// allocates nothing but once after a reload. The result is read-only: state
// that changes while the game runs belongs in components or resources.
func (r *Room) Props() worldfile.Props {
	if r.world == nil || !r.spawned {
		return nil
	}
	r.world.e.currentRoom(r.world)
	return r.world.latest.props
}

// WorldProps returns the custom properties of the room's world.
func (r *Room) WorldProps() worldfile.Props {
	if r.world == nil || !r.spawned {
		return nil
	}
	_, f := r.world.e.currentRoom(r.world)
	return f.Props
}

// LayerProps returns the custom properties of the world layer id, of any
// kind; they are the same in every room. It is empty for an unknown layer.
func (r *Room) LayerProps(id string) worldfile.Props {
	if r.world == nil || !r.spawned {
		return nil
	}
	_, f := r.world.e.currentRoom(r.world)
	l, ok := f.Layer(id)
	if !ok {
		return nil
	}
	return l.Props
}
