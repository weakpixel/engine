package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/resolver"
)

// idRefs resolves entity references of a document being applied: ids name
// the entities the objects will have once it is applied.
type idRefs map[string]ecs.Entity

func (r idRefs) RefEntity(id string) (ecs.Entity, error) {
	if e, ok := r[id]; ok {
		return e, nil
	}
	return ecs.Entity{}, fmt.Errorf("no object with id %q", id)
}

func (r idRefs) RefID(e ecs.Entity) (string, error) {
	for id, en := range r {
		if en == e {
			return id, nil
		}
	}
	return "", fmt.Errorf("entity %v is not an object of the document", e)
}

// planned is the new state of one object of the document being applied.
type planned struct {
	doc    docObject
	entity ecs.Entity
	create bool // a new entity (new id, or another prefab or part)
	set    []any
	// setKeys are the keys of set, in the same order.
	setKeys []string
	remove  []ecs.ComponentID
	comps   map[string]string
}

// apply makes the document match text (see Session.Apply). With force, every
// component is set even when its JSON did not change (Stop uses it to undo
// what Play changed).
func (s *Session) apply(text []byte, force bool) error {
	docs, _, err := parseDocument(text)
	if err != nil {
		return err
	}
	if s.world == nil {
		var errs []error
		for i, d := range docs {
			if d.Layer != "" {
				errs = append(errs, fmt.Errorf(`objects[%d]: "layer" is a field of the objects of world rooms, not of documents`, i))
			}
		}
		if err := errors.Join(errs...); err != nil {
			return err
		}
	} else {
		s.world.placed = nil
	}
	docs, err = s.expand(docs)
	if err != nil {
		return err
	}
	if err := s.checkParents(docs); err != nil {
		return err
	}
	docs = s.playedObjects(docs)
	w := s.e.World()

	// Which objects need a new entity (a new id, or another prefab or
	// part), and which old ones go away. Created
	// entities exist before decoding, so references to them resolve; they
	// are deleted again if the document turns out to be invalid.
	plan := make([]*planned, len(docs))
	refs := make(idRefs, len(docs))
	for id := range s.rooms.lost {
		refs[id] = ecs.Entity{} // a reference to an object that is gone
	}
	byID := make(map[string]*planned, len(docs))
	changedSet := false
	for i, d := range docs {
		p := &planned{doc: d, comps: map[string]string{}}
		old := s.objs[d.ID]
		if old == nil || old.prefab != d.Prefab || old.part != d.Part {
			if d.Prefab != "" {
				p.entity = w.NewEntity(god.PrefabPartTag(d.Prefab, d.Part))
			} else {
				p.entity = w.NewEntity()
			}
			p.create = true
			changedSet = true
		} else {
			p.entity = old.entity
		}
		plan[i] = p
		refs[d.ID] = p.entity
		byID[d.ID] = p
	}
	for _, id := range s.order {
		if byID[id] == nil {
			changedSet = true
		}
	}

	// Decode every component that changed, in the document's asset scope.
	if r := worldResolver(w); r != nil && s.document.Scope() != nil {
		prev := r.Scope()
		r.SetScope(s.document.Scope())
		defer r.SetScope(prev)
	}
	var errs []error
	for i, p := range plan {
		old := s.objs[p.doc.ID]
		// The registered components the document or the old state has, so
		// a removed component is removed from the entity too.
		keys := slices.Collect(maps.Keys(p.doc.Components))
		if !p.create {
			keys = slices.AppendSeq(keys, maps.Keys(old.comps))
		}
		comps := god.ObjectComponents(slices.Values(keys))
		changed := make([]bool, len(comps))
		// A tag or parent can change the origin while the stored Pos stays the same.
		spaceChanged := false
		drawnChanged := s.world.layerChanged(rootID(p.doc))
		onScreen := s.world.onScreen(rootID(p.doc))
		if !p.create && old.onScreen != onScreen {
			spaceChanged, drawnChanged = true, true
			if _, own := p.doc.Components["ScreenSpace"]; !onScreen && !own && ecs.HasComp[gfx.ScreenSpace](w, p.entity) {
				p.remove = append(p.remove, ecs.RegisterComp[gfx.ScreenSpace]())
			}
		}
		for j, c := range comps {
			raw, present := p.doc.Components[c.Key()]
			if !p.create && (c.Key() == "ScreenSpace" || c.Key() == "Parent") {
				_, had := old.comps[c.Key()]
				spaceChanged = spaceChanged || present != had
			}
			if !present {
				if !p.create && w.HasComp(p.entity, c.RuntimeID) {
					p.remove = append(p.remove, c.RuntimeID)
					drawnChanged = drawnChanged || worldDrawnKeys[c.Key()]
				}
				continue
			}
			compact := compactJSON(raw)
			p.comps[c.Key()] = compact
			changed[j] = p.create || force || old.comps[c.Key()] != compact || changedSet && hasEntityField(c.Schema)
			drawnChanged = drawnChanged || changed[j] && worldDrawnKeys[c.Key()]
		}
		for j, c := range comps {
			raw, present := p.doc.Components[c.Key()]
			// In a world room every drawn component is set again when one
			// changes: placeWorld resolves them into the band together.
			resetTransform := spaceChanged && c.Key() == TransformKey
			if !present || !changed[j] && !(s.world != nil && (resetTransform || drawnChanged && worldDrawnKeys[c.Key()])) {
				continue
			}
			v, err := god.DecodeComponent(w, c, raw, refs)
			if err != nil {
				errs = append(errs, fmt.Errorf("objects[%d] (%s): %s: %w", i, p.doc.ID, c.Key(), err))
				continue
			}
			p.set = append(p.set, v)
			p.setKeys = append(p.setKeys, c.Key())
		}
	}
	if err := errors.Join(errs...); err != nil {
		for _, p := range plan {
			if p.create {
				w.DeleteEntity(p.entity)
			}
		}
		return err
	}

	// Valid: delete what is gone or replaced, then write the new state.
	for _, id := range s.order {
		old := s.objs[id]
		if old == nil {
			continue // already gone (Stop drops objects the game deleted)
		}
		if p := byID[id]; p == nil || p.create {
			if w.IsAlive(old.entity) {
				w.DeleteEntity(old.entity)
			}
		}
	}
	objs := make(map[string]*object, len(plan))
	order := make([]string, len(plan))
	docObjs := make([]god.Object, len(plan))
	for i, p := range plan {
		if len(p.remove) > 0 {
			w.RemoveComp(p.entity, p.remove...)
		}
		if len(p.set) > 0 {
			w.SetComp(p.entity, p.set...)
		}
		s.placeWorld(w, p.entity, rootID(p.doc), p.setKeys)
		objs[p.doc.ID] = &object{id: p.doc.ID, prefab: p.doc.Prefab, part: p.doc.Part, root: rootID(p.doc), entity: p.entity, comps: p.comps, onScreen: s.world.onScreen(rootID(p.doc))}
		order[i] = p.doc.ID
		docObjs[i] = god.Object{ID: p.doc.ID, Prefab: p.doc.Prefab, Part: p.doc.Part, Entity: p.entity}
	}
	s.objs, s.order, s.doc = objs, order, slices.Clone(text)
	maps.DeleteFunc(s.reserved, func(id string, _ bool) bool { return objs[id] != nil })
	s.document.SetObjects(docObjs)
	// SetComp of a present component writes in place, which the collision
	// Space does not notice by itself for static colliders.
	staticsChanged(w)

	// Selected objects that are gone drop out of the selection.
	sel := slices.DeleteFunc(slices.Clone(s.selection), func(id string) bool { return objs[id] == nil })
	s.setSelection(sel...)
	return nil
}

// rootID is the id of the instance root of d: its own id, or its id
// without the `/<part>` suffix for a part.
func rootID(d docObject) string {
	if d.Part == "" {
		return d.ID
	}
	return strings.TrimSuffix(d.ID, "/"+d.Part)
}

// encode returns the JSON of the component with key (Name or "group.Name") of the
// object with id, as the document holds it.
func (s *Session) encode(id, key string) (json.RawMessage, error) {
	o := s.objs[id]
	refs := make(idRefs, len(s.objs))
	for oid, ob := range s.objs {
		refs[oid] = ob.entity
	}
	w := s.e.World()
	if c, ok := god.LookupComponent(god.SplitKey(key)); ok && w.HasComp(o.entity, c.RuntimeID) {
		return god.EncodeComponent(w, c, s.documentValue(o, key, w.GetComp(o.entity, c.RuntimeID)), refs)
	}
	return nil, fmt.Errorf("editor: object %s has no component %s", id, key)
}

// worldResolver returns the engine's asset resolver (game.Engine installs a
// *resolver.Resolver), or nil.
func worldResolver(w *ecs.World) *resolver.Resolver {
	rp := ecs.GetResourceOrNil[god.AssetResolver](w)
	if rp == nil {
		return nil
	}
	r, _ := (*rp).(*resolver.Resolver)
	return r
}
