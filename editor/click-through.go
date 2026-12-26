package editor

import (
	"slices"

	"github.com/weakpixel/engine/gfx"
)

// Objects of several layers often lie over each other. A click selects the
// first one under the cursor ([Session.pickAll]), and clicking again on the
// same spot goes through the ones below it. A press on the selected object
// drags it also when another one covers it, so whether a press is a click is
// only known on release: until then the object a click would select waits in
// mouseState.clickTo.

// clickSlopPx is how far apart, in device-independent window pixels, two
// clicks may be to count as clicks on the same spot.
const clickSlopPx = 4

// clickSpot is the world position of the last click that selected an object;
// set is false when something else happened since.
type clickSpot struct {
	pos gfx.Vec2
	set bool
}

// near reports whether p is on the spot, with perUnit window pixels per
// world unit.
func (c clickSpot) near(p gfx.Vec2, perUnit float32) bool {
	return c.set && p.Sub(c.pos).Len()*perUnit <= clickSlopPx*float32(deviceScale())
}

// pressObject handles a left press at the world position p on an object: it
// selects or toggles it and starts a drag. again says that the last click was
// on the same spot. It returns false when no object is there.
func (s *Session) pressObject(p gfx.Vec2, again bool) bool {
	ids := s.pickAll(p)
	if s.alt {
		// Alt selects the whole instance, not the part under the cursor.
		ids = s.rootsOfParts(ids)
	}
	if len(ids) == 0 {
		return false
	}
	if s.mod {
		s.toggle(ids[0], p)
		return true
	}
	next := s.clickTarget(ids, again)
	// The root of a prefab stage cannot be dragged, so selected alone it does
	// not hold the press back from the object over it.
	grabbed := slices.IndexFunc(ids, func(id string) bool {
		return slices.Contains(s.selection, id) && (len(s.selection) > 1 || !s.anchored(id))
	})
	if grabbed < 0 {
		s.setSelection(next)
		s.beginMove(p, bothAxes, next, s.selection)
	} else {
		s.beginMove(p, bothAxes, ids[grabbed], s.selection)
	}
	s.mouse.clickTo = next
	return true
}

// toggle adds the object id to the selection and starts dragging all of it
// from the world position p, or removes id when it is selected.
func (s *Session) toggle(id string, p gfx.Vec2) {
	if i := slices.Index(s.selection, id); i >= 0 {
		s.setSelection(slices.Delete(slices.Clone(s.selection), i, i+1)...)
		return
	}
	s.setSelection(append(slices.Clone(s.selection), id)...)
	s.beginMove(p, bothAxes, id, s.selection)
}

// clickTarget returns which of the objects ids, all under the cursor, a click
// selects: the first one, or, for a click on the same spot again, the one
// after the selected object, starting over after the last.
func (s *Session) clickTarget(ids []string, again bool) string {
	if again && len(s.selection) == 1 {
		// Index is -1 for a selected object that is not here: the first one.
		return ids[(slices.Index(ids, s.selection[0])+1)%len(ids)]
	}
	return ids[0]
}

// clickThroughGizmo lets a click on a gizmo go on through the objects under
// it: the arrows start at the selected object's position, right where it was
// clicked. Only a click on the same spot again does; any other click on a
// gizmo keeps the selection.
func (s *Session) clickThroughGizmo(p gfx.Vec2, again bool) {
	if !again || s.mod {
		return
	}
	ids := s.pickAll(p)
	if s.alt {
		ids = s.rootsOfParts(ids)
	}
	if slices.Contains(ids, s.selection[0]) {
		s.mouse.clickTo = s.clickTarget(ids, again)
	}
}

// rootsOfParts replaces the parts of prefab instances in ids by their
// instance roots, each once.
func (s *Session) rootsOfParts(ids []string) []string {
	var out []string
	for _, id := range ids {
		if root := s.rootOfPart(id); !slices.Contains(out, root) {
			out = append(out, root)
		}
	}
	return out
}
