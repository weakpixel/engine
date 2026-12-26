package worldfile

import "maps"

// EffectRange returns the index of the lowest layer that the effect of layer
// i covers ([Layer.EffectFrom]); the highest is i itself. In a file that
// [Decode] refused it may be i for a bad EffectFrom.
func (f *File) EffectRange(i int) int {
	if from, ok := f.LayerIndex(f.Layers[i].EffectFrom); ok && from < i {
		return from
	}
	return i
}

// CoveredBy returns the index of the layer whose effect covers layer i
// together with others, and false when none does. The layer that has the
// effect is not covered by itself.
func (f *File) CoveredBy(i int) (int, bool) {
	for j := i + 1; j < len(f.Layers); j++ {
		if f.EffectRange(j) <= i {
			return j, true
		}
	}
	return 0, false
}

// checkEffectRanges reports every EffectFrom that names no layer behind its
// own, and every covered layer that has an effect too. A covered layer has no
// EffectFrom either, so two ranges never share a layer.
func (f *File) checkEffectRanges(e *errs) {
	inRooms := make(map[string]string) // layer id to a room with an effect on it
	for _, r := range f.Rooms {
		for id := range maps.Keys(r.Effects) {
			if _, shows := r.Effects[id].Over(nil); shows && inRooms[id] == "" {
				inRooms[id] = r.ID
			}
		}
	}
	for i, l := range f.Layers {
		path := itemPath("layers", l.ID, i)
		if l.EffectFrom != "" && f.EffectRange(i) == i {
			if _, ok := f.LayerIndex(l.EffectFrom); ok {
				e.add(path+".effectFrom", "layer %q is not behind this one", l.EffectFrom)
			} else {
				e.add(path+".effectFrom", "unknown layer %q", l.EffectFrom)
			}
		}
		by, ok := f.CoveredBy(i)
		if !ok {
			continue
		}
		owner := f.Layers[by].ID
		if l.Effect != nil {
			e.add(path+".effect", "the effect of layer %q covers this layer, so it has none of its own", owner)
		}
		if l.EffectFrom != "" {
			e.add(path+".effectFrom", "the effect of layer %q covers this layer, so it has none of its own", owner)
		}
		if room := inRooms[l.ID]; room != "" {
			e.add(path, "the effect of layer %q covers this layer, but room %q has an effect on it", owner, room)
		}
	}
}
