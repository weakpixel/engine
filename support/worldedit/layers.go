package worldedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/jsonedit"
)

// CreateLayer inserts l into the world's layers at index (0 is the back,
// len(layers) the front), with only the fields that are set. The id must be
// new and not empty, the kind one of [worldfile.Kinds] with the fields its
// kind allows (a tile layer needs at least one tileset), and the world may
// have at most [worldfile.MaxLayers] layers afterwards. Rooms are not
// touched: the new layer is empty in every room.
func CreateLayer(doc []byte, l worldfile.Layer, index int) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	switch {
	case l.ID == "":
		return nil, errors.New("worldedit: a layer needs an id")
	case !slices.Contains(worldfile.Kinds, l.Kind):
		return nil, fmt.Errorf("worldedit: layer %q needs a kind, one of %v", l.ID, worldfile.Kinds)
	case index < 0 || index > len(w.f.Layers):
		return nil, fmt.Errorf("worldedit: layer index %d is out of range [0, %d]", index, len(w.f.Layers))
	}
	if _, ok := w.f.LayerIndex(l.ID); ok {
		return nil, fmt.Errorf("worldedit: the world already has a layer %q", l.ID)
	}
	if len(w.f.Layers) >= worldfile.MaxLayers {
		return nil, fmt.Errorf("worldedit: a world has at most %d layers", worldfile.MaxLayers)
	}
	text, err := marshal(l)
	if err != nil {
		return nil, err
	}
	return done(jsonedit.Insert(doc, text, index, "layers"))
}

// DuplicateLayer inserts a copy of the layer id as newID directly in front of
// it, with every setting and custom property but no name, so a
// list shows the two apart, and with an effect that covers the copy alone.
// The editor's snap grid of the layer is copied too.
//
// With content, every room that has cells, a picture or effect values of its
// own for the layer gets the same for the copy; without, the copy is empty in
// every room. Objects are never copied, because their ids are unique in a
// room and other objects refer to them: the copy of an objects layer is empty.
func DuplicateLayer(doc []byte, id, newID string, content bool) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, ok := w.f.LayerIndex(id)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", id)
	}
	if newID == "" {
		return nil, errors.New("worldedit: a layer needs an id")
	}
	if _, taken := w.f.LayerIndex(newID); taken {
		return nil, fmt.Errorf("worldedit: the world already has a layer %q", newID)
	}
	if len(w.f.Layers) >= worldfile.MaxLayers {
		return nil, fmt.Errorf("worldedit: a world has at most %d layers", worldfile.MaxLayers)
	}
	span, err := jsonedit.Find(doc, "layers", i)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	layer, err := set(doc[span.Start:span.End:span.End], newID, "id")
	if err == nil && w.f.Layers[i].Name != "" {
		layer, err = jsonedit.Delete(layer, "name")
	}
	if err == nil {
		// The layers behind stay with the original's effect.
		layer, err = remove(layer, "effectFrom")
	}
	if err != nil {
		return done(nil, err)
	}
	next, err := jsonedit.Insert(doc, layer, i+1, "layers")
	if err == nil {
		next, err = copyMember(next, id, newID, "editor", "layerGrids")
	}
	for ri := range w.f.Rooms {
		if !content || err != nil {
			break
		}
		if next, err = copyMember(next, id, newID, "rooms", ri, "layers"); err == nil {
			next, err = copyMember(next, id, newID, "rooms", ri, "effects")
		}
	}
	return done(next, err)
}

// copyMember adds the value of the member id of the object at path as newID.
// Without the member it changes nothing.
func copyMember(doc []byte, id, newID string, path ...any) ([]byte, error) {
	span, err := jsonedit.Find(doc, append(slices.Clone(path), id)...)
	if errors.Is(err, jsonedit.ErrNotFound) {
		return doc, nil
	}
	if err != nil {
		return nil, err
	}
	return jsonedit.Set(doc, slices.Clone(doc[span.Start:span.End]), append(slices.Clone(path), newID)...)
}

// MoveLayer moves the layer id to position index of the layers (0 is the
// back, len(layers)-1 the front), keeping its text. Every layer between
// the two positions shifts one band, so what they draw changes order;
// rooms are not touched, they name layers by id.
//
// The layers that its effect covers ([worldfile.Layer.EffectFrom]) go along. A layer
// that lands between the layers another effect covers is covered too, which
// is an error for one with an effect of its own; one that leaves them is not
// covered any more, and "effectFrom" follows.
func MoveLayer(doc []byte, id string, index int) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	from, ok := w.f.LayerIndex(id)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", id)
	}
	if index < 0 || index >= len(w.f.Layers) {
		return nil, fmt.Errorf("worldedit: layer index %d is out of range [0, %d]", index, len(w.f.Layers)-1)
	}
	ids := layerIDsOf(w.f)
	order := reorder(w.f, from, index)
	next := doc
	// The effect ranges first, while the layers are where w.f has them.
	for owner, l := range w.f.Layers {
		if l.EffectFrom == "" || owner == from {
			continue
		}
		first := rangeAfter(w.f, owner, order, moving(w.f, from))
		if err := w.checkMoveInto(owner, first, order, from); err != nil {
			return nil, err
		}
		if first != l.EffectFrom {
			if next, err = setEffectFrom(next, owner, first); err != nil {
				return done(nil, err)
			}
		}
	}
	// One entry after the other to its place; the front ones first when the
	// layer moves forward, so that a move of one layer moves only its text.
	place := func(at int) {
		if was := slices.Index(ids, order[at]); was != at && err == nil {
			next, err = moveLayerText(next, was, at)
			ids = slices.Insert(slices.Delete(ids, was, was+1), at, order[at])
		}
	}
	if index > from {
		for at := range slices.Backward(order) {
			place(at)
		}
	} else {
		for at := range order {
			place(at)
		}
	}
	return done(next, err)
}

// layerIDsOf returns the ids of the layers, back to front.
func layerIDsOf(f *worldfile.File) []string {
	ids := make([]string, len(f.Layers))
	for i, l := range f.Layers {
		ids[i] = l.ID
	}
	return ids
}

// layerKeys are the members of a layer that [SetLayer] writes, in the order
// of [worldfile.Layer]: every one but "id", "kind" and "props" (see [SetProp]).
var layerKeys = []string{
	"name", "effect", "effectFrom", "ySort", "screen", "offset", "opacity", "parallax", "visible", "tint", "shader", "shaderParams",
	"tilesets", "chunked", "collisionCategory", "oneWay", "dataOnly", "image", "repeatX", "repeatY", "scroll",
}

// SetLayer sets every field of the layer l.ID to those of l but its id, its
// custom properties and its kind (see [RenameLayer] and [SetProp]; a kind
// never changes, delete the layer and create another). Only the fields that change are written; a field at its
// zero value (or nil) is removed. The fields must fit the kind.
//
// A tile layer's Tilesets may gain tilesets and be reordered. A tileset
// that a room's cells of the layer use may not be removed (the error names
// the rooms). When the first tileset changes, the cells of every room are
// rewritten so that each keeps its tile: a cell without a set names the
// old first tileset, and one of the new first tileset loses its set.
//
// The Effect may not be removed while a room has an effect of its own on the
// layer (the error names the rooms), because what the room leaves out would
// change: use [RemoveLayerEffect].
func SetLayer(doc []byte, l worldfile.Layer) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, ok := w.f.LayerIndex(l.ID)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", l.ID)
	}
	old := w.f.Layers[i]
	if l.Kind != old.Kind {
		return nil, fmt.Errorf("worldedit: layer %q is a %s layer; its kind does not change", l.ID, old.Kind)
	}
	if old.Effect != nil && l.Effect == nil {
		if err := w.checkNoRoomEffects(l.ID); err != nil {
			return nil, err
		}
	}
	before, err := members(old)
	if err != nil {
		return nil, err
	}
	after, err := members(l)
	if err != nil {
		return nil, err
	}
	next := doc
	for _, key := range layerKeys {
		b, inBefore := before[key]
		a, inAfter := after[key]
		switch {
		case inAfter && (!inBefore || string(a) != string(b)):
			next, err = jsonedit.Set(next, a, "layers", i, key)
		case !inAfter && inBefore:
			next, err = jsonedit.Delete(next, "layers", i, key)
		}
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	for _, ts := range l.Tilesets {
		if _, ok := w.f.TilesetIndex(ts); !ok {
			return nil, fmt.Errorf("worldedit: layer %q: unknown tileset %q", l.ID, ts)
		}
	}
	if l.Kind == worldfile.KindTiles {
		if next, err = w.retileCells(next, &old, &l); err != nil {
			return nil, err
		}
	}
	return done(next, nil)
}

// members returns the JSON members of l as it is written.
func members(l worldfile.Layer) (map[string]json.RawMessage, error) {
	text, err := marshal(l)
	if err != nil {
		return nil, err
	}
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(text, &m); err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	return m, nil
}

// retileCells keeps the rooms' cells of the tile layer naming the same
// tiles when its tilesets change from old to l, or refuses a removal of a
// tileset the cells use.
func (w *world) retileCells(doc []byte, old, l *worldfile.Layer) ([]byte, error) {
	var users []string
	for _, ref := range w.f.Rooms {
		r, err := w.f.Room(ref.ID)
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
		c := r.Layers[l.ID]
		for _, t := range c.Tiles {
			if !t.Empty && !slices.Contains(l.Tilesets, old.TilesetOf(t)) {
				users = append(users, ref.ID+" uses "+old.TilesetOf(t))
				break
			}
		}
	}
	if len(users) > 0 {
		return nil, fmt.Errorf("worldedit: layer %q still has cells of a removed tileset: %v", l.ID, users)
	}
	if len(old.Tilesets) == 0 || len(l.Tilesets) == 0 || old.Tilesets[0] == l.Tilesets[0] {
		return doc, nil
	}
	return w.eachTiles(doc, l.ID, func(t worldfile.Tile) worldfile.Tile {
		set := old.TilesetOf(t)
		if set == l.Tilesets[0] {
			set = ""
		}
		t.Set = set
		return t
	})
}

// eachTiles rewrites the tiles of the tile layer id in every room that has
// cells in it, with f applied to each non-empty cell. Rooms whose cells do
// not change keep every byte.
func (w *world) eachTiles(doc []byte, id string, f func(worldfile.Tile) worldfile.Tile) ([]byte, error) {
	for ri, ref := range w.f.Rooms {
		r, err := w.f.Room(ref.ID)
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
		c, ok := r.Layers[id]
		if !ok || len(c.Tiles) == 0 {
			continue
		}
		tiles := slices.Clone(c.Tiles)
		changed := false
		for j, t := range tiles {
			if t.Empty {
				continue
			}
			if nt := f(t); nt != t {
				tiles[j], changed = nt, true
			}
		}
		if !changed {
			continue
		}
		if doc, err = set(doc, tiles, "rooms", ri, "layers", id, "tiles"); err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	return doc, nil
}
