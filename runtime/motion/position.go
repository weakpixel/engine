package motion

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/physics"
)

// FieldFor returns the field the tween m animates on entity e: m.Field, or
// for an empty Field the position field the engine picks from what e has:
// "KinematicTarget.Target" for a body driven by tweens,
// "Parent.Local.Pos" for a child the hierarchy places from its parent, and
// "Transform.Pos" for any other object. Editors use it to know what a
// motion moves.
func FieldFor(w *ecs.World, e ecs.Entity, m *Tween) string {
	if m.Field != "" {
		return m.Field
	}
	switch {
	case w.HasComp(e, physics.CID_KinematicTarget):
		return "KinematicTarget.Target"
	case followsParent(w, e):
		return "Parent.Local.Pos"
	}
	return "Transform.Pos"
}

// IsPositionField reports whether the field name (as in [Tween.Field])
// places an object: the fields an editor can draw as a point in the level.
func IsPositionField(name string) bool {
	switch name {
	case "Transform.Pos", "Parent.Local.Pos", "KinematicTarget.Target":
		return true
	}
	return false
}

// Move returns the end point of a tween of a position field as a Vec2, and
// whether it is relative to the start. An empty Value is [DefaultMove],
// relative. ok is false when Value is not a Vec2 (the tween would be
// refused).
func (m *Tween) Move() (v gfx.Vec2, relative, ok bool) {
	if m.Value == nil {
		return DefaultMove, true, true
	}
	v, err := decodeValue[gfx.Vec2](m.Value, Vec2)
	return v, m.Relative, err == nil
}

// followsParent reports whether the hierarchy stage places e from its
// parent every tick.
func followsParent(w *ecs.World, e ecs.Entity) bool {
	p := ecs.GetCompOrNil[hierarchy.Parent](w, e)
	return p != nil && p.Local.PlaceMode == hierarchy.PlaceRelative
}
