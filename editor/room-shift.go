package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/support/worldedit"
)

// This file keeps what a room holds where it is in the world when a resize
// moves the room's top-left corner. World content is placed
// relative to that corner (an object's Transform, a layer's cellOrigin and
// offset), so a corner that moved by d needs every one of them shifted by -d.
// The shifts are computed from the document's text, not from entities,
// because the overview spawns no objects.

// pendingResize is a resize whose shifts wait for prefabs to load: an
// instance's Transform is the prefab's, with the instance's overrides over it.
type pendingResize struct {
	ev RoomResize
	// d is how far the room's position moved.
	d gfx.Vec2
}

// resizeEvent reports a finished resize of room id: its new rectangle, and
// when the position moved, the shifts that keep the room's content in place.
// A shift that needs a prefab that is still loading waits for it
// ([Session.finishResizes]).
func (s *Session) resizeEvent(r Room) {
	ms := &s.mouse
	ev := RoomResize{Room: r.ID, Position: r.Position, Size: r.Size}
	d := r.Position.Sub(ms.roomStart)
	if d == (gfx.Vec2{}) {
		s.emit(ev)
		return
	}
	pr := pendingResize{ev: ev, d: d}
	if !s.completeResize(&pr) {
		s.world.resizing = append(s.world.resizing, pr)
		return
	}
	s.emit(pr.ev)
}

// completeResize adds the shifts to pr.ev and reports whether it is done,
// false while a prefab it needs is loading. A prefab that failed to load
// leaves its instance unshifted and is a warning.
func (s *Session) completeResize(pr *pendingResize) bool {
	v := s.world
	room, err := v.file.Room(pr.ev.Room)
	if err != nil {
		v.warn(fmt.Errorf("world: resize of room %q: %w", pr.ev.Room, err))
		return true
	}
	pr.ev.Layers = v.layerShifts(room, pr.d)
	edits, err := s.objectShifts(room, pr.d)
	if errors.Is(err, errPending) {
		return false
	}
	if err != nil {
		v.warn(err)
	}
	pr.ev.Edits = edits
	return true
}

// finishResizes emits the resizes whose prefabs finished loading. It runs at
// the start of every edit tick.
func (s *Session) finishResizes() {
	v := s.world
	if v == nil || len(v.resizing) == 0 {
		return
	}
	waiting := v.resizing[:0]
	var done []RoomResize
	for _, pr := range v.resizing {
		if s.completeResize(&pr) {
			done = append(done, pr.ev)
			continue
		}
		waiting = append(waiting, pr)
	}
	v.resizing = waiting
	for _, ev := range done {
		s.emit(ev)
	}
}

// loadRoomPrefabs starts loading the prefabs of the room's instances, so
// that they are ready when a resize of the room ends.
func (s *Session) loadRoomPrefabs(id string) {
	v := s.world
	room, err := v.file.Room(id)
	if err != nil {
		return
	}
	for _, o := range room.Objects {
		if o.Prefab != "" {
			s.prefab(o.Prefab) // only starts the load; errors come back at the end
		}
	}
}

// layerShifts returns the new cellOrigin of the room's cells of each tile
// layer when its corner moved by d, in layer order. The resize moved the
// corner by whole tiles ([Session.resizedRect]), so the cells keep their
// world position; d is rounded to whole cells against float error. Image
// layers have no shift: a picture is placed from the room's corner.
func (w *worldView) layerShifts(room *worldfile.Room, d gfx.Vec2) []worldedit.LayerShift {
	var out []worldedit.LayerShift
	k := image.Pt(int(math.Round(float64(d.X/w.tileSize.X))), int(math.Round(float64(d.Y/w.tileSize.Y))))
	for _, l := range w.file.Layers {
		c, ok := room.Layers[l.ID]
		if l.Kind != worldfile.KindTiles || !ok {
			continue
		}
		out = append(out, worldedit.LayerShift{Layer: l.ID, CellOrigin: worldfile.Point{X: c.CellOrigin.X - k.X, Y: c.CellOrigin.Y - k.Y}})
	}
	return out
}

// posJSON is the JSON of a Vec2 as a component holds it.
type posJSON struct{ X, Y float32 }

// objectShifts returns the Transform edit of every root record of room (one
// without a Parent): its Pos moved by -d. A plain record's edit is its
// Transform as the file holds it, an instance's the override of its Transform.
// It returns errPending while an instance's prefab loads, and, with the edits
// it could make, an error naming the instances whose prefab failed.
func (s *Session) objectShifts(room *worldfile.Room, d gfx.Vec2) ([]Edit, error) {
	var edits []Edit
	var errs []error
	pending := false
	for _, o := range room.Objects {
		var doc docObject
		if err := json.Unmarshal(o.Record, &doc); err != nil {
			errs = append(errs, fmt.Errorf("world: rooms[%s].objects[%s]: %w", room.ID, o.ID, err))
			continue
		}
		if _, child := doc.Components["Parent"]; child {
			continue // placed relative to its parent
		}
		if s.world.table.Screen(o.Layer) {
			continue // in screen pixels
		}
		pos, screen, err := s.recordPos(doc)
		if errors.Is(err, errPending) {
			pending = true
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("world: rooms[%s].objects[%s]: not shifted by the resize: %w", room.ID, o.ID, err))
			continue
		}
		if screen {
			continue
		}
		e, err := transformEdit(doc, pos.Sub(d))
		if err != nil {
			errs = append(errs, fmt.Errorf("world: rooms[%s].objects[%s]: %w", room.ID, o.ID, err))
			continue
		}
		edits = append(edits, e)
	}
	if pending {
		return nil, errPending
	}
	return edits, errors.Join(errs...)
}

// recordPos returns the position and screen tag of a root record: its own, or for an
// instance the prefab's with the instance's overrides over it.
func (s *Session) recordPos(doc docObject) (gfx.Vec2, bool, error) {
	comps := doc.Components
	if doc.Prefab != "" {
		p, err := s.prefab(doc.Prefab)
		if err != nil {
			return gfx.Vec2{}, false, fmt.Errorf("prefab %q: %w", doc.Prefab, err)
		}
		objs, err := p.ExpandInstance(god.PrefabEntry{ID: doc.ID, Components: doc.Components, Children: doc.Children})
		if err != nil {
			return gfx.Vec2{}, false, err
		}
		comps = objs[0].Components
	}
	var t struct{ Pos posJSON }
	if raw := comps[TransformKey]; raw != nil {
		if err := json.Unmarshal(raw, &t); err != nil {
			return gfx.Vec2{}, false, fmt.Errorf("Transform: %w", err)
		}
	}
	return gfx.Vec2{X: t.Pos.X, Y: t.Pos.Y}, comps["ScreenSpace"] != nil, nil
}

// transformEdit is the Edit that puts the record's Transform at pos: the
// record's own Transform with the new Pos, pruned like every written
// component, or for an instance the override of its Transform with Pos
// added (an override keeps only what differs, and the shifted Pos does).
func transformEdit(doc docObject, pos gfx.Vec2) (Edit, error) {
	fields := map[string]json.RawMessage{}
	if raw := doc.Components[TransformKey]; raw != nil {
		if err := json.Unmarshal(raw, &fields); err != nil {
			return Edit{}, fmt.Errorf("Transform: %w", err)
		}
	}
	p, err := json.Marshal(posJSON{X: pos.X, Y: pos.Y})
	if err != nil {
		return Edit{}, err
	}
	fields["Pos"] = p
	raw, err := json.Marshal(fields)
	if err != nil {
		return Edit{}, err
	}
	e := Edit{ID: doc.ID, Component: TransformKey, JSON: raw, Override: doc.Prefab != ""}
	if doc.Prefab == "" {
		if c, ok := god.LookupComponent(god.SplitKey(TransformKey)); ok {
			if pruned, err := c.Schema.Prune(raw); err == nil {
				e.JSON = pruned
			}
		}
	}
	return e, nil
}
