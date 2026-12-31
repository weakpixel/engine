package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// This file copies objects of a document and makes the records of a paste or
// a duplicate. The session changes nothing itself: the shell appends the
// records to the document's text as one change. The [Clip] is the shell's
// too, so a copy outlives the open file.

// Clip is a copy of objects ([Session.CopyObjects]) that
// [Session.PasteObjects] makes new objects of, in any room or prefab of the
// game. It does not change with the objects it was made from. A shell keeps
// it, as JSON when it likes, and reads nothing out of it.
type Clip struct {
	// From is the path of the file the objects were in ([Config.Path]).
	From    string       `json:"from"`
	Objects []ClipObject `json:"objects"`
}

// ClipObject is one object of a [Clip].
type ClipObject struct {
	ID     string `json:"id"`
	Prefab string `json:"prefab,omitempty"`
	// Layer is the world layer of the object, "" for none.
	Layer string `json:"layer,omitempty"`
	// Record is the object as its document had it, without the layer.
	Record json.RawMessage `json:"record"`
	// Place is where the object was. It is nil for one that needs no place of
	// its own: it has no Transform, or is attached to an object of the clip.
	Place *ClipPlace `json:"place,omitempty"`
}

// ClipPlace is the placement of an object in the editor's world.
type ClipPlace struct {
	Pos   gfx.Vec2 `json:"pos"`
	Rot   float32  `json:"rot"`
	Scale gfx.Vec2 `json:"scale"`
	// Parent is the id of the object outside of the clip that this one was
	// attached to, "" for none.
	Parent string `json:"parent,omitempty"`
	// Screen is set for an object with a gfx.ScreenSpace of its own.
	Screen bool `json:"screen,omitempty"`
}

// CopyObjects copies the objects ids, and the objects attached to them,
// directly or through others. A part of a prefab instance cannot stand alone:
// it copies its instance. Ids of no object are ignored; the clip is empty when
// none is left. It is an error during Play and before a document is open.
func (s *Session) CopyObjects(ids ...string) (Clip, error) {
	if err := s.clipboardReady(); err != nil {
		return Clip{}, err
	}
	roots := s.withAttached(ids)
	clip := Clip{From: s.cfg.Path}
	if len(roots) == 0 {
		return clip, nil
	}
	var doc struct{ Objects []json.RawMessage }
	if err := json.Unmarshal(s.doc, &doc); err != nil {
		return Clip{}, fmt.Errorf("editor: %w", err)
	}
	for _, record := range doc.Objects {
		var head struct{ ID, Prefab string }
		if err := json.Unmarshal(record, &head); err != nil {
			return Clip{}, fmt.Errorf("editor: %w", err)
		}
		if !roots[head.ID] || s.objs[head.ID] == nil {
			continue
		}
		o := ClipObject{ID: head.ID, Prefab: head.Prefab, Record: slices.Clone(record)}
		if s.world != nil {
			o.Layer = s.world.layers[head.ID]
		}
		if parent := s.parentID(head.ID); parent == "" || !roots[s.objs[parent].root] {
			o.Place = s.placeOf(head.ID, parent)
		}
		clip.Objects = append(clip.Objects, o)
	}
	return clip, nil
}

// clipboardReady is the error of copying or pasting now.
func (s *Session) clipboardReady() error {
	switch {
	case s.document == nil:
		return errors.New("no document is open")
	case s.play:
		return errors.New("stop Play first")
	}
	return nil
}

// withAttached returns the document entries (instance roots, never parts) of
// the objects ids and of everything attached to them.
func (s *Session) withAttached(ids []string) map[string]bool {
	roots := map[string]bool{}
	for _, id := range ids {
		if o := s.objs[id]; o != nil {
			roots[o.root] = true
		}
	}
	for grown := true; grown; {
		grown = false
		for _, id := range s.order {
			o, parent := s.objs[id], s.parentID(id)
			if parent != "" && !roots[o.root] && roots[s.objs[parent].root] {
				roots[o.root], grown = true, true
			}
		}
	}
	return roots
}

// parentID returns the id of the object that the Parent component of the
// object id names in the document, "" for none.
func (s *Session) parentID(id string) string {
	var p struct{ Entity *string }
	raw := s.objs[id].comps[ParentKey]
	// The document was decoded before, so its JSON is valid.
	if raw == "" || json.Unmarshal([]byte(raw), &p) != nil || p.Entity == nil || s.objs[*p.Entity] == nil {
		return ""
	}
	return *p.Entity
}

// placeOf returns where the object id is now, nil when it has no Transform.
func (s *Session) placeOf(id, parent string) *ClipPlace {
	t := s.transformOf(id)
	if t == nil {
		return nil
	}
	o := s.objs[id]
	return &ClipPlace{
		Pos: s.objectWorldPoint(o.entity, t.Pos), Rot: t.Rot, Scale: scaleOrOne(t.Scale),
		Parent: parent, Screen: o.comps["ScreenSpace"] != "",
	}
}

// PasteObjects returns new objects made from clip, as the records a shell
// appends to the document (in a world, to the open room), with ids that are
// not used there. The object closest to the middle of the copied ones goes to
// the mouse, or to the middle of the view while the mouse is outside, rounded
// as the snap mode says; held modifier keys do not count, since the paste key
// has one. The others keep their distance to it. Where such an object is
// already, the paste goes one grid cell further.
//
// References among the objects follow the copies. One to another object stays
// when clip is from the open file and the object still exists, else it becomes
// null, and an object that was attached to it stands alone at its place, or is
// attached to the root in a prefab [Stage]. An object keeps its layer when the
// world has an objects layer of that id, else it goes on
// [Session.DefaultBand].
//
// It is an error during Play, before a document is open, in a world's
// overview, and for a clip that cannot be read.
func (s *Session) PasteObjects(clip Clip) ([]json.RawMessage, error) {
	return s.PasteObjectsAt(clip, s.pointerWorld())
}

// PasteObjectsAt is [Session.PasteObjects] at the world position p instead of
// the mouse, for a menu that was opened there.
func (s *Session) PasteObjectsAt(clip Clip, p gfx.Vec2) ([]json.RawMessage, error) {
	anchor, err := s.pasteReady(clip)
	if err != nil || anchor == nil {
		return s.newObjects(clip, gfx.Vec2{}, err)
	}
	screen := s.pastesOnScreen(*anchor)
	at := s.snapPlace(p, s.pasteLayer(*anchor), screen)
	step := s.cellStep(s.pasteLayer(*anchor))
	for range maxPasteSteps {
		if !s.occupied(*anchor, at) {
			break
		}
		at = at.Add(step)
	}
	return s.newObjects(clip, at.Sub(anchor.Place.Pos), nil)
}

// DuplicateObjects returns copies of the objects ids as [Session.CopyObjects]
// and [Session.PasteObjects] make them, one grid cell right and down of the
// originals. It returns nil when ids names no object.
func (s *Session) DuplicateObjects(ids ...string) ([]json.RawMessage, error) {
	clip, err := s.CopyObjects(ids...)
	if err != nil {
		return nil, err
	}
	anchor, err := s.pasteReady(clip)
	var step gfx.Vec2
	if anchor != nil {
		step = s.cellStep(anchor.Layer)
	}
	return s.newObjects(clip, step, err)
}

// maxPasteSteps bounds the search for a free place of a paste.
const maxPasteSteps = 100

// pasteReady returns the object of clip that a paste puts at the mouse, nil
// when none has a place.
func (s *Session) pasteReady(clip Clip) (*ClipObject, error) {
	if err := s.clipboardReady(); err != nil {
		return nil, err
	}
	if s.world != nil && s.world.room == "" {
		return nil, errors.New("the world overview has no objects: open a room")
	}
	var bounds gfx.Rect
	first := true
	for _, o := range clip.Objects {
		if o.Place == nil {
			continue
		}
		p := o.Place.Pos
		if first {
			bounds, first = gfx.Rect{Min: p, Max: p}, false
			continue
		}
		bounds.Min = gfx.Vec2{X: min(bounds.Min.X, p.X), Y: min(bounds.Min.Y, p.Y)}
		bounds.Max = gfx.Vec2{X: max(bounds.Max.X, p.X), Y: max(bounds.Max.Y, p.Y)}
	}
	middle := bounds.Min.Add(bounds.Max).Mul(0.5)
	var best *ClipObject
	for i := range clip.Objects {
		o := &clip.Objects[i]
		if o.Place != nil && (best == nil || o.Place.Pos.Sub(middle).Len() < best.Place.Pos.Sub(middle).Len()) {
			best = o
		}
	}
	return best, nil
}

// pointerWorld is the world position of the mouse, or of the middle of the
// view while the mouse is not over it.
func (s *Session) pointerWorld() gfx.Vec2 {
	size, p := s.screenSize(), s.mouse.pos
	if s.pointerOut.Load() || p.X < 0 || p.Y < 0 || p.X >= float32(size.X) || p.Y >= float32(size.Y) {
		return s.e.Camera().Pos
	}
	return s.e.Camera().ScreenToWorld(p, size)
}

// layerGrid is the grid objects of a layer snap to, [Session.Grid] outside a
// world.
func (s *Session) layerGrid(layer string) Grid {
	if s.world != nil {
		return s.world.grid(layer)
	}
	return s.Grid()
}

// cellStep is the distance of one cell of the layer's grid, right and down.
func (s *Session) cellStep(layer string) gfx.Vec2 { return s.layerGrid(layer).CellSize }

// snapPlace rounds the world position p of an object on layer as the snap
// mode without held keys says. It is the position in the document that is
// rounded, which for a screen object is in pixels of the screen.
func (s *Session) snapPlace(p gfx.Vec2, layer string, screen bool) gfx.Vec2 {
	g := pixelGrid
	switch s.snap {
	case SnapFree:
		return p
	case SnapGrid:
		g = s.layerGrid(layer)
		g.Origin = s.DocumentPos(g.Origin)
	}
	if screen {
		return s.screenToWorld(g.Snap(s.ScreenPos(p), bothAxes))
	}
	var origin gfx.Vec2
	if s.world != nil {
		origin = s.world.pos
	}
	return g.Snap(s.DocumentPos(p), bothAxes).Add(origin)
}

// occupied reports whether an object like o, of the same prefab or with the
// same components, is at the world position p.
func (s *Session) occupied(o ClipObject, p gfx.Vec2) bool {
	var rec struct{ Components map[string]json.RawMessage }
	_ = json.Unmarshal(o.Record, &rec) // newObjects reports a bad record
	alike := func(other *object) bool {
		if other.part != "" || other.prefab != o.Prefab {
			return false
		}
		if o.Prefab != "" {
			return true
		}
		for key := range rec.Components {
			if _, ok := other.comps[key]; !ok && key != ParentKey {
				return false
			}
		}
		return true
	}
	return slices.ContainsFunc(s.order, func(id string) bool {
		other := s.objs[id]
		t := s.transformOf(id)
		return t != nil && alike(other) && s.objectWorldPoint(other.entity, t.Pos).Sub(p).Len() < 0.01
	})
}

// pasteLayer is the layer a paste puts o on, "" outside a world.
func (s *Session) pasteLayer(o ClipObject) string {
	if s.world == nil {
		return ""
	}
	if l, ok := s.world.file.Layer(o.Layer); ok && l.Kind == worldfile.KindObjects {
		return o.Layer
	}
	return s.DefaultBand()
}

// pastesOnScreen reports whether a paste of o has its position in screen
// pixels.
func (s *Session) pastesOnScreen(o ClipObject) bool {
	return o.Place.Screen || s.world != nil && s.world.table.Screen(s.pasteLayer(o))
}

// newObjects returns the records of clip's objects moved by d, with new ids.
// A non-nil err is returned as it is.
func (s *Session) newObjects(clip Clip, d gfx.Vec2, err error) ([]json.RawMessage, error) {
	if err != nil {
		return nil, err
	}
	ids := s.newIDs(clip)
	ref := func(id string) string { return s.pastedRef(clip, ids, id) }
	var out []json.RawMessage
	for _, o := range clip.Objects {
		rec, err := decodeRecord(o.Record)
		if err != nil {
			return nil, fmt.Errorf("the copy of %q: %w", o.ID, err)
		}
		if err := rec.mapRefs(ref); err != nil {
			return nil, fmt.Errorf("the copy of %q: %w", o.ID, err)
		}
		if o.Place != nil {
			if err := s.place(rec, o, d, ref); err != nil {
				return nil, fmt.Errorf("the copy of %q: %w", o.ID, err)
			}
		}
		raw, err := rec.encode(ids[o.ID], s.pasteLayer(o))
		if err != nil {
			return nil, fmt.Errorf("the copy of %q: %w", o.ID, err)
		}
		out = append(out, raw)
	}
	for _, id := range ids {
		s.reserved[id] = true
	}
	return out, nil
}

// newIDs maps the ids of clip's objects to unused ones: "crate" and "crate-2"
// become the next free "crate-<n>".
func (s *Session) newIDs(clip Clip) map[string]string {
	out := make(map[string]string, len(clip.Objects))
	taken := map[string]bool{}
	for _, o := range clip.Objects {
		id := nextID(o.ID, func(id string) bool { return s.objs[id] != nil || s.reserved[id] || taken[id] })
		out[o.ID], taken[id] = id, true
	}
	return out
}

// nextID is the id of a copy of id: "crate" and "crate-2" give the "crate-<n>"
// with the lowest n, from 1, that is not used.
func nextID(id string, used func(id string) bool) string {
	if i := strings.LastIndexByte(id, '-'); i > 0 {
		if _, err := strconv.ParseUint(id[i+1:], 10, 32); err == nil {
			id = id[:i]
		}
	}
	for n := 1; ; n++ {
		if next := id + "-" + strconv.Itoa(n); !used(next) {
			return next
		}
	}
}

// pastedRef is the id that a reference to the object id of a clip's file has
// in the copy, "" for none.
func (s *Session) pastedRef(clip Clip, ids map[string]string, id string) string {
	root, part, isPart := strings.Cut(id, "/")
	if next, ok := ids[root]; ok {
		if isPart {
			return next + "/" + part
		}
		return next
	}
	if clip.From == s.cfg.Path && s.objs[id] != nil {
		return id
	}
	return ""
}

// place writes where the copy of o goes, d away from the original, into rec:
// relative to its parent when it still has one, else (in a prefab stage) to
// the root, else as its Transform.
func (s *Session) place(rec *record, o ClipObject, d gfx.Vec2, ref func(string) string) error {
	at := gfx.Transform{Pos: o.Place.Pos.Add(d), Rot: o.Place.Rot, Scale: o.Place.Scale}
	if parent := o.Place.Parent; parent != "" && ref(parent) != "" {
		return rec.setLocal(roundVec(s.localIn(parent, at).Pos))
	}
	if o.Place.Parent != "" {
		delete(rec.comps, ParentKey)
	}
	if s.cfg.Stage != nil && len(s.order) > 0 {
		root := s.order[0]
		l := s.localIn(root, at)
		return rec.attach(root, roundVec(l.Pos), l.Rot, l.Scale)
	}
	pos := s.DocumentPos(at.Pos)
	if s.pastesOnScreen(o) {
		pos = s.ScreenPos(at.Pos)
	}
	if err := rec.setComp(TransformKey, "Pos", roundVec(pos)); err != nil || o.Place.Parent == "" {
		return err
	}
	// The Transform of an attached object came from its parent.
	return errors.Join(rec.setComp(TransformKey, "Rot", at.Rot), rec.setComp(TransformKey, "Scale", roundVec(at.Scale)))
}

// localIn is the placement at, in the editor's world, relative to the object
// id.
func (s *Session) localIn(id string, at gfx.Transform) hierarchy.Local {
	o := s.objs[id]
	at.Pos = s.objectPoint(o.entity, at.Pos)
	parent := gfx.Transform{Scale: gfx.Vec2{X: 1, Y: 1}}
	if t := ecs.GetCompOrNil[gfx.Transform](s.e.World(), o.entity); t != nil {
		parent = *t
	}
	return hierarchy.LocalOf(parent, at)
}

// roundVec rounds to thousandths, which removes the noise that adding and
// subtracting positions leaves in the file.
func roundVec(v gfx.Vec2) gfx.Vec2 {
	round := func(f float32) float32 {
		out, _ := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'f', 3, 32), 32)
		return float32(out) + 0 // no negative zero
	}
	return gfx.Vec2{X: round(v.X), Y: round(v.Y)}
}

// record is an object record taken apart to be changed. Members it does not
// know stay as they are.
type record struct {
	members  map[string]json.RawMessage
	comps    map[string]json.RawMessage
	children map[string]map[string]json.RawMessage // nil parts are removed ones
}

func decodeRecord(raw json.RawMessage) (*record, error) {
	r := &record{comps: map[string]json.RawMessage{}}
	if err := json.Unmarshal(raw, &r.members); err != nil {
		return nil, err
	}
	if c, ok := r.members["components"]; ok {
		if err := json.Unmarshal(c, &r.comps); err != nil {
			return nil, err
		}
	}
	if c, ok := r.members["children"]; ok {
		if err := json.Unmarshal(c, &r.children); err != nil {
			return nil, err
		}
	}
	if r.members == nil || r.comps == nil {
		return nil, errors.New("not an object record")
	}
	return r, nil
}

// mapRefs replaces the ids of other objects in the components.
func (r *record) mapRefs(ref func(string) string) error {
	replace := func(comps map[string]json.RawMessage) error {
		for key, raw := range comps {
			next, err := god.MapEntityRefs(key, raw, ref)
			if err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			comps[key] = next
		}
		return nil
	}
	errs := []error{replace(r.comps)}
	for _, comps := range r.children {
		errs = append(errs, replace(comps))
	}
	return errors.Join(errs...)
}

// setComp sets the field name of the component key, which it adds when it is
// missing.
func (r *record) setComp(key, name string, value any) error {
	next, err := withMember(r.comps[key], name, value)
	r.comps[key] = next
	return err
}

// setLocal sets the position of an attached object relative to its parent.
func (r *record) setLocal(pos gfx.Vec2) error {
	var parent struct{ Local json.RawMessage }
	if raw := r.comps[ParentKey]; raw != nil {
		if err := json.Unmarshal(raw, &parent); err != nil {
			return err
		}
	}
	local, err := withMember(parent.Local, "Pos", pos)
	if err != nil {
		return err
	}
	return r.setComp(ParentKey, "Local", local)
}

// attach makes the object a child of the object root.
func (r *record) attach(root string, pos gfx.Vec2, rot float32, scale gfx.Vec2) error {
	local := map[string]any{"Pos": pos}
	if rot != 0 {
		local["Rot"] = rot
	}
	if scale = roundVec(scale); scale != (gfx.Vec2{X: 1, Y: 1}) {
		local["Scale"] = scale
	}
	raw, err := json.Marshal(map[string]any{"Entity": root, "Local": local})
	r.comps[ParentKey] = raw
	return err
}

// encode returns the record with the id, on layer ("" for none).
func (r *record) encode(id, layer string) (json.RawMessage, error) {
	set := func(key string, v any) error {
		raw, err := json.Marshal(v)
		r.members[key] = raw
		return err
	}
	errs := []error{set("id", id), set("components", r.comps)}
	if r.children != nil {
		errs = append(errs, set("children", r.children))
	}
	delete(r.members, "layer")
	if layer != "" {
		errs = append(errs, set("layer", layer))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return r.ordered()
}

// ordered encodes the members in the order files have them: the id, what kind
// of object it is, then its content.
func (r *record) ordered() (json.RawMessage, error) {
	first := []string{"id", "layer", "prefab"}
	var rest []string
	for key := range r.members {
		if !slices.Contains(first, key) {
			rest = append(rest, key)
		}
	}
	slices.Sort(rest)
	slices.Reverse(rest) // "components" before "children"
	var b bytes.Buffer
	b.WriteByte('{')
	for _, key := range append(first, rest...) {
		raw, ok := r.members[key]
		if !ok {
			continue
		}
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		name, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		b.Write(name)
		b.WriteByte(':')
		b.Write(raw)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// withMember returns the JSON object raw (empty or null for {}) with the
// member name set to value.
func withMember(raw json.RawMessage, name string, value any) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
	}
	v, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	obj[name] = v
	return json.Marshal(obj)
}
