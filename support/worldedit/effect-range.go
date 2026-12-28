package worldedit

import (
	"fmt"
	"slices"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/jsonedit"
)

// This file keeps the layers that an effect covers together
// (worldfile.Layer.EffectFrom) through edits of the list of layers.

// covered returns the ids of the layers under layer i that its effect covers,
// back to front.
func covered(f *worldfile.File, i int) []string {
	var ids []string
	for _, l := range f.Layers[f.EffectRange(i):i] {
		ids = append(ids, l.ID)
	}
	return ids
}

// hasEffect reports whether layer i has an effect of its own, in the world or
// in a room, or covers other layers.
func hasEffect(f *worldfile.File, i int) bool {
	l := f.Layers[i]
	return l.Effect != nil || l.EffectFrom != "" || slices.ContainsFunc(f.Rooms, func(r worldfile.RoomRef) bool {
		_, shows := r.Effects[l.ID].Over(nil)
		return shows
	})
}

// moving returns the ids of the layers that a move of layer i moves: those its
// effect covers and itself, back to front.
func moving(f *worldfile.File, i int) []string { return append(covered(f, i), f.Layers[i].ID) }

// reorder returns the ids of the layers after the move of layer from to
// index. The layers that its effect covers go along, right behind it.
func reorder(f *worldfile.File, from, index int) []string {
	block := moving(f, from)
	var ids []string
	for _, l := range f.Layers {
		if !slices.Contains(block, l.ID) {
			ids = append(ids, l.ID)
		}
	}
	return slices.Insert(ids, max(0, index-(len(block)-1)), block...)
}

// rangeAfter returns the EffectFrom of layer owner once the layers are in the
// order ids. The covered layers that still follow each other right behind the
// owner stay, and so does every layer moved between them; "" is none left.
// moved are the layers that were moved or deleted.
func rangeAfter(f *worldfile.File, owner int, ids, moved []string) string {
	was := covered(f, owner)
	at := slices.Index(ids, f.Layers[owner].ID)
	from := ""
	for i := at - 1; i >= 0; i-- {
		switch {
		case slices.Contains(was, ids[i]):
			from = ids[i]
		case !slices.Contains(moved, ids[i]):
			return from
		}
	}
	return from
}

// checkMoveInto refuses a move after which the layer moved, which has an
// effect of its own, is among the layers that another effect covers.
func (w *world) checkMoveInto(owner int, from string, ids []string, moved int) error {
	id := w.f.Layers[moved].ID
	first, last := slices.Index(ids, from), slices.Index(ids, w.f.Layers[owner].ID)
	if at := slices.Index(ids, id); first <= at && at < last && hasEffect(w.f, moved) {
		return fmt.Errorf("worldedit: layer %q has an effect of its own, so it cannot go between the layers that the effect of %q covers", id, w.f.Layers[owner].ID)
	}
	return nil
}

// setEffectFrom writes the EffectFrom of layer i of doc, "" to remove it.
func setEffectFrom(doc []byte, i int, from string) ([]byte, error) {
	if from == "" {
		return remove(doc, "layers", i, "effectFrom")
	}
	return set(doc, from, "layers", i, "effectFrom")
}

// moveLayerText moves entry from of "layers" to index, keeping its text.
func moveLayerText(doc []byte, from, index int) ([]byte, error) {
	span, err := jsonedit.Find(doc, "layers", from)
	if err != nil {
		return nil, err
	}
	text := slices.Clone(doc[span.Start:span.End])
	next, err := jsonedit.Delete(doc, "layers", from)
	if err != nil {
		return nil, err
	}
	return jsonedit.Insert(next, text, index, "layers")
}
