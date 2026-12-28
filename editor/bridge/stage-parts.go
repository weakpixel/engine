package bridge

import (
	"encoding/json"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// attachToRoot returns the new object obj, placed at pos in world space,
// attached to the prefab's root when the session is a prefab stage: every
// object of a prefab after the first is a part that must reach the root
// through Parent (prefab "<key>": object "<id>" is not attached to the
// root), so a part created in the stage gets a Parent naming the root, with
// its Local set from pos and the root's placement. An object that has a
// Parent keeps it. Outside a stage, or before the stage has a root, obj
// comes back unchanged.
func (b *Bridge) attachToRoot(obj json.RawMessage, pos gfx.Vec2) (json.RawMessage, error) {
	ids := b.IDs()
	if !b.InStage() || len(ids) == 0 {
		return obj, nil
	}
	var o map[string]json.RawMessage
	if err := json.Unmarshal(obj, &o); err != nil {
		return nil, err
	}
	comps := map[string]json.RawMessage{}
	if raw, ok := o["components"]; ok {
		if err := json.Unmarshal(raw, &comps); err != nil {
			return nil, err
		}
	}
	if _, ok := comps[editor.ParentKey]; ok {
		return obj, nil
	}
	root := ids[0]
	parent, err := json.Marshal(stageParent{Entity: root, Local: b.localTo(root, pos)})
	if err != nil {
		return nil, err
	}
	comps[editor.ParentKey] = parent
	if o["components"], err = json.Marshal(comps); err != nil {
		return nil, err
	}
	out, err := json.Marshal(o)
	if err != nil {
		return nil, fmt.Errorf("attach to %s: %w", root, err)
	}
	return out, nil
}

// stageParent is the Parent a part created in a prefab stage gets: the
// root's id and the offset from it, the other Local fields at their
// defaults (left out, as files leave them).
type stageParent struct {
	Entity string     `json:"Entity"`
	Local  stageLocal `json:"Local"`
}

type stageLocal struct {
	Pos gfx.Vec2 `json:"Pos"`
	Rot float32  `json:"Rot,omitempty"`
}

// localTo is the Local of an object at pos in world space attached to the
// object id: relative to its live Transform, or pos itself when it has
// none.
func (b *Bridge) localTo(id string, pos gfx.Vec2) stageLocal {
	world := gfx.Transform{Pos: pos, Scale: gfx.Vec2{X: 1, Y: 1}}
	parent := gfx.Transform{Scale: gfx.Vec2{X: 1, Y: 1}}
	if e, ok := b.Entity(id); ok {
		if t := ecs.GetCompOrNil[gfx.Transform](b.Engine().World(), e); t != nil {
			parent = *t
		}
	}
	l := hierarchy.LocalOf(parent, world)
	return stageLocal{Pos: l.Pos, Rot: l.Rot}
}
