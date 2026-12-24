package god

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/ecs"
)

// Object pairs an object of a document with the entity that holds its
// components. Deserialize returns these in document order; passing the
// result straight to Serialize writes back the same document shape.
type Object struct {
	// ID is the object's document id ("id" in the document), unique within
	// one document. It is empty for objects without one. Entity references
	// (component fields of type ecs.Entity) point at objects by ID.
	ID string
	// Prefab is the key of the prefab the object is an instance of, or "".
	// Deserialize fills it for entries with a "prefab", [Objects] from the
	// entity's [PrefabInstance] tag; Serialize then writes only what
	// differs from the prefab.
	Prefab string
	// Part is the id within the prefab of an object that is not the root of
	// its instance: `sword` or `horse/saddle` for an object of a
	// multi-object prefab. It is "" for plain objects and instance roots.
	// Its ID is `<root ID>/<Part>`. Deserialize returns the parts of an
	// instance right after its root, in prefab order; Serialize folds them
	// back into the root's entry as "children".
	Part   string
	Entity ecs.Entity
}

// instance is one object of a Deserialize stream.
type instance struct {
	ID         string                     `json:"id"`
	Prefab     string                     `json:"prefab"`
	Components map[string]json.RawMessage `json:"components"`
	// Children are the overrides of the parts of a prefab instance, see
	// [PrefabEntry.Children].
	Children map[string]json.RawMessage `json:"children"`
	// Group and Class are read only to reject them with a clear message:
	// objects have no class (see [checkNoClass]).
	Group json.RawMessage `json:"group"`
	Class json.RawMessage `json:"class"`
}

// errClass is the message of [ErrClass].
const errClass = `object classes were removed: delete "class" and "group" from the object`

// ErrClass is the error for an object of a document or prefab that still
// has "class" or "group": object classes left the GOD, an object is the set
// of components it holds. Editors and tools that read documents themselves
// report it too.
var ErrClass = errors.New(errClass)

// checkNoClass rejects an object that has a "class" or a "group".
func checkNoClass(in instance) error {
	if in.Class != nil || in.Group != nil {
		return ErrClass
	}
	return nil
}

// Deserialize reads a JSON document of the form
//
//	{"objects": [{"id": "hero", "components": {"Transform": {...}, "g.Comp": {...}}}, ...]}
//
// and creates one entity per object in world, with the object's components.
// "id" is optional and must be unique; component fields of type ecs.Entity
// hold the id of another object of the document (or null), forward
// references included. Each component must be a registered component type
// with a valid value (see [CheckComponents]); an object may hold any set of
// them. An object with a "class" or a "group" is an error: objects have no
// class. It returns the objects in input order. On error no entity of this
// call remains in the world.
//
// An entry with "prefab": "<key>" is an instance of that prefab, found
// through the world's [PrefabSource]: its components are overrides merged
// over the prefab's (see [Prefab]).
// Such entities also get a [PrefabInstance] tag. An instance of a prefab
// with several objects (it needs an "id") also creates the other objects,
// returned right after the root with ids `<id>/<part>` and [Object.Part]
// set; "children" overrides them (see [PrefabEntry]). Authored ids must not
// contain "/".
func Deserialize(world *ecs.World, r io.Reader) ([]Object, error) {
	return DeserializeWith(world, r, nil)
}

// DeserializeWith is [Deserialize] for a document whose objects may refer to
// entities that exist already: a reference to an id that no object of the
// document has resolves to existing[id]. The existing entities are not
// changed and not returned. A room uses it when one of its objects is still
// alive from an earlier visit (see game.Room.TakeObjects).
func DeserializeWith(world *ecs.World, r io.Reader, existing map[string]ecs.Entity) ([]Object, error) {
	insts, _, err := readDocument(r)
	if err != nil {
		return nil, err
	}

	// Phase 0: an instance of a prefab becomes plain objects, one for each
	// object of the prefab.
	flat := make([]flatInstance, 0, len(insts))
	var errs []error
	for i, in := range insts {
		if err := checkAuthoredID(in.ID); err != nil {
			errs = append(errs, fmt.Errorf("objects[%d]: %w", i, err))
		}
		if err := checkNoClass(in); err != nil {
			errs = append(errs, fmt.Errorf("objects[%d]: %w", i, err))
			continue
		}
		if in.Prefab == "" {
			if in.Children != nil {
				errs = append(errs, fmt.Errorf("objects[%d]: \"children\" needs a \"prefab\"", i))
			}
			flat = append(flat, flatInstance{instance: in, origin: i})
			continue
		}
		objs, err := expandInstance(world, in)
		if err != nil {
			errs = append(errs, fmt.Errorf("objects[%d]: %w", i, err))
			continue
		}
		for _, o := range objs {
			flat = append(flat, flatInstance{
				instance: instance{ID: o.ID, Prefab: in.Prefab, Components: o.Components},
				part:     o.Part, origin: i,
			})
		}
	}

	// Phase 1: check every object and collect the ids, so that references
	// (which may point forward) can be resolved in phase 2.
	seen := make(map[string]int, len(flat))
	for i, f := range flat {
		if err := CheckComponents(f.Components); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.label(), err))
		}
		if f.ID == "" {
			continue
		}
		if first, dup := seen[f.ID]; dup {
			errs = append(errs, fmt.Errorf("%s: duplicate id %q (first used by %s)", f.label(), f.ID, flat[first].label()))
			continue
		}
		seen[f.ID] = i
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	// Phase 2: one entity per object (a prefab instance's with its tag),
	// then decode every object's components with references resolved and
	// set them at once.
	objs := make([]Object, len(flat))
	for i, f := range flat {
		var e ecs.Entity
		if f.Prefab != "" {
			e = world.NewEntity(prefabPartTag(f.Prefab, f.part))
		} else {
			e = world.NewEntity()
		}
		objs[i] = Object{ID: f.ID, Prefab: f.Prefab, Part: f.part, Entity: e}
	}
	refs := objectRefsWith(objs, existing)
	for i, f := range flat {
		values, err := decodeInstance(world, f.instance, refs)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.label(), err))
			continue
		}
		world.SetComp(objs[i].Entity, values...)
	}
	if err := errors.Join(errs...); err != nil {
		for _, o := range objs {
			world.DeleteEntity(o.Entity)
		}
		return nil, err
	}
	return objs, nil
}

// readDocument reads a serialized GOD document: {"name": "...", "objects":
// [...]}, nothing else, and nothing after it. The optional "name" is a label
// for editors; it is returned (or "") and only prefabs keep it.
func readDocument(r io.Reader) (insts []instance, name string, err error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var doc struct {
		Name    string      `json:"name"`
		Objects *[]instance `json:"objects"`
	}
	if err := dec.Decode(&doc); err != nil {
		return nil, "", fmt.Errorf("deserialize: %w", err)
	}
	if doc.Objects == nil {
		return nil, "", errors.New("deserialize: missing \"objects\"")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, "", errors.New("deserialize: unexpected data after the JSON document")
	}
	return *doc.Objects, doc.Name, nil
}

// flatInstance is one object of a Deserialize stream after prefab instances
// are expanded: an instance of a multi-object prefab gives several.
type flatInstance struct {
	instance
	// part is the object's part id within its prefab, "" for roots and plain
	// objects.
	part string
	// origin is the index of the document entry it comes from.
	origin int
}

// label names the object in errors: its entry, and the part for the
// objects an instance expands to.
func (f flatInstance) label() string {
	if f.part != "" {
		return fmt.Sprintf("objects[%d] part %q", f.origin, f.part)
	}
	return fmt.Sprintf("objects[%d]", f.origin)
}

// expandInstance turns an entry with a "prefab" into plain objects through
// the world's PrefabSource.
func expandInstance(world *ecs.World, in instance) ([]ExpandedObject, error) {
	p, err := lookupPrefab(worldPrefabSource(world), in.Prefab)
	if err != nil {
		return nil, err
	}
	return p.ExpandInstance(in.entry())
}

// decodeInstance decodes the components of one checked object. Data-only
// components (see [RegisterDataOnly]) have no Go type and are skipped.
func decodeInstance(world *ecs.World, obj instance, refs Refs) ([]any, error) {
	values := make([]any, 0, len(obj.Components))
	var errs []error
	for _, c := range ObjectComponents(maps.Keys(obj.Components)) {
		v, err := DecodeComponent(world, c, obj.Components[c.Key()], refs)
		if err != nil {
			errs = append(errs, fmt.Errorf("component %s: %w", c.Key(), err))
			continue
		}
		values = append(values, v)
	}
	return values, errors.Join(errs...)
}

// Serialize writes one JSON document to w with one entry per Object, in
// argument order — the inverse of Deserialize. Each object gets every
// registered component type its entity has, internal ones included (a save
// keeps run-time state such as a script's data), each pruned against its
// defaults. Errors are prefixed with the object's index ("objects[i]:
// ..."). The whole document is built before anything is written, so on
// error nothing reaches w.
//
// Entity references are written as object ids: an object's id is its
// Object.ID, and a referenced object without one gets "_<i>" (its index in
// objs). "id" is written only for objects that have one after that, so a
// document without references has no ids. A reference to an entity that is
// not among objs, and two objects with the same id, are errors.
//
// An Object with a Prefab is written as an instance of that prefab (found
// through the world's [PrefabSource]): "prefab", and as "components" only what differs from the prefab (a removed
// optional component is null); "components" is left out when nothing
// differs. The objects of an instance with [Object.Part] set (their ID is
// `<root ID>/<Part>`) are not entries of their own: they are folded into
// the root's "children", again as what differs from the prefab, and a part
// of the prefab that is not among objs is written as null. A part without
// its root among objs, or with another ID, is an error.
//
// Panics with "ecs: invalid or stale entity: <e>" if any Entity is stale
// (see the ecs panic table).
func Serialize(world *ecs.World, w io.Writer, objs ...Object) error {
	type docObject struct {
		ID         string          `json:"id,omitempty"`
		Prefab     string          `json:"prefab,omitempty"`
		Components json.RawMessage `json:"components,omitempty"`
		Children   json.RawMessage `json:"children,omitempty"`
	}
	entries := make([]docObject, len(objs))

	refs := newSerializeRefs(objs)
	parts, errs := groupParts(objs)
	for i, obj := range objs {
		if obj.Part != "" {
			continue
		}
		if err := checkAuthoredID(obj.ID); err != nil {
			errs = append(errs, fmt.Errorf("objects[%d]: %w", i, err))
		}
		if obj.Prefab != "" {
			comps, children, err := encodeInstance(world, objs, i, parts[i], refs)
			if err != nil {
				errs = append(errs, fmt.Errorf("objects[%d]: %w", i, err))
			}
			entries[i] = docObject{Prefab: obj.Prefab, Components: comps, Children: children}
			continue
		}
		comps, err := encodeComponents(world, obj.Entity, refs)
		if err != nil {
			errs = append(errs, fmt.Errorf("objects[%d]: %w", i, err))
		}
		entries[i] = docObject{Components: comps}
	}
	ids := make(map[string]int, len(objs))
	for i := range objs {
		id := refs.id(i)
		if id == "" {
			continue
		}
		if first, dup := ids[id]; dup {
			errs = append(errs, fmt.Errorf("objects[%d]: duplicate id %q (first used by objects[%d])", i, id, first))
		}
		ids[id] = i
		entries[i].ID = id
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}

	doc := struct {
		Objects []docObject `json:"objects"`
	}{Objects: make([]docObject, 0, len(objs))}
	for i, obj := range objs {
		if obj.Part == "" {
			doc.Objects = append(doc.Objects, entries[i])
		}
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// groupParts finds the root of each object with a Part: the object with
// the same Prefab and the ID the part's ID minus "/<Part>". It returns the
// parts of each root by root index and part id, and the problems found.
func groupParts(objs []Object) (map[int]map[string]int, []error) {
	roots := map[string]int{}
	for i, o := range objs {
		if o.Prefab != "" && o.Part == "" && o.ID != "" {
			roots[o.ID] = i
		}
	}
	parts := map[int]map[string]int{}
	var errs []error
	for i, o := range objs {
		if o.Part == "" {
			continue
		}
		rootID, ok := strings.CutSuffix(o.ID, "/"+o.Part)
		root, found := roots[rootID]
		switch {
		case o.Prefab == "":
			errs = append(errs, fmt.Errorf("objects[%d]: part %q without a prefab", i, o.Part))
		case !ok:
			errs = append(errs, fmt.Errorf("objects[%d]: part %q of prefab %q needs the ID \"<root ID>/%s\", has %q", i, o.Part, o.Prefab, o.Part, o.ID))
		case !found || objs[root].Prefab != o.Prefab:
			errs = append(errs, fmt.Errorf("objects[%d]: part %q of prefab %q has no root object %q", i, o.Part, o.Prefab, rootID))
		default:
			if parts[root] == nil {
				parts[root] = map[string]int{}
			}
			parts[root][o.Part] = i
		}
	}
	return parts, errs
}

// serializeRefs are the Refs of Serialize: Object.ID, or "_<i>" for a
// referenced object without one.
type serializeRefs struct {
	objs       []Object
	index      map[ecs.Entity]int
	referenced []bool
}

func newSerializeRefs(objs []Object) *serializeRefs {
	r := &serializeRefs{objs: objs, index: make(map[ecs.Entity]int, len(objs)), referenced: make([]bool, len(objs))}
	for i, o := range objs {
		if _, dup := r.index[o.Entity]; !dup {
			r.index[o.Entity] = i
		}
	}
	return r
}

// id is the final id of objs[i]: its own, its automatic one, or "".
func (r *serializeRefs) id(i int) string {
	switch {
	case r.objs[i].ID != "":
		return r.objs[i].ID
	case r.referenced[i]:
		return "_" + strconv.Itoa(i)
	}
	return ""
}

func (r *serializeRefs) RefID(e ecs.Entity) (string, error) {
	i, ok := r.index[e]
	if !ok {
		return "", fmt.Errorf("reference to entity %v, which is not one of the serialized objects", e)
	}
	r.referenced[i] = true
	return r.id(i), nil
}

func (r *serializeRefs) RefEntity(string) (ecs.Entity, error) {
	return ecs.Entity{}, errors.New("serializeRefs: decoding is not supported")
}

// SerializeComponents returns the JSON `components` object of e: a map of
// component key ("Name" or "group.Name") to its JSON value, for every
// registered component type e has, as [Serialize] writes them. Use it to
// embed object data in your own file format. It has no document, so a non-zero entity reference is an
// error ("no Refs for entity reference"); use [EncodeComponent] with Refs
// for those.
//
// Panics with "ecs: invalid or stale entity: <e>" if e is stale.
func SerializeComponents(world *ecs.World, e ecs.Entity) (json.RawMessage, error) {
	return encodeComponents(world, e, nil)
}

// encodeInstance writes objs[root], an instance of the prefab it names,
// as the overrides of its "components" and "children": only what differs
// from the prefab, nil if nothing does. parts are the instance's other
// objects, by part id.
func encodeInstance(world *ecs.World, objs []Object, root int, parts map[string]int, refs Refs) (comps, children json.RawMessage, err error) {
	obj := objs[root]
	p, err := lookupPrefab(worldPrefabSource(world), obj.Prefab)
	if err != nil {
		return nil, nil, err
	}
	if len(p.parts) > 1 && obj.ID == "" {
		return nil, nil, fmt.Errorf("instance of multi-object prefab %q needs an ID", p.key)
	}
	// The prefab's objects in the document's ids are what the entities
	// are compared with.
	base, err := p.ExpandInstance(PrefabEntry{ID: obj.ID})
	if err != nil {
		return nil, nil, err
	}
	var errs []error
	for _, name := range sortedKeys(parts) {
		if !slices.ContainsFunc(base, func(o ExpandedObject) bool { return o.Part == name }) {
			errs = append(errs, fmt.Errorf("prefab %q has no object %q", p.key, name))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}

	over, err := encodeOverrides(world, base[0], obj.Entity, refs)
	if err != nil {
		return nil, nil, err
	}
	kids := map[string]json.RawMessage{}
	for _, b := range base[1:] {
		i, ok := parts[b.Part]
		if !ok {
			kids[b.Part] = json.RawMessage("null")
			continue
		}
		o, err := encodeOverrides(world, b, objs[i].Entity, refs)
		if err != nil {
			errs = append(errs, fmt.Errorf("part %q: %w", b.Part, err))
		} else if len(o) > 0 {
			kids[b.Part] = o
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}
	if len(over) > 0 {
		comps = over
	}
	if len(kids) > 0 {
		if children, err = json.Marshal(kids); err != nil {
			return nil, nil, err
		}
	}
	return comps, children, nil
}

// encodeOverrides returns the JSON of the components of e that differ from
// those of base, an object of the prefab expanded for the document, or nil.
func encodeOverrides(world *ecs.World, base ExpandedObject, e ecs.Entity, refs Refs) (json.RawMessage, error) {
	comps, err := encodeComponentMap(world, e, refs)
	if err != nil {
		return nil, err
	}
	over, err := diffComponents(base.Components, comps)
	if err != nil || len(over) == 0 {
		return nil, err
	}
	return json.Marshal(over)
}

func encodeComponents(world *ecs.World, e ecs.Entity, refs Refs) (json.RawMessage, error) {
	out, err := encodeComponentMap(world, e, refs)
	if err != nil {
		return nil, err
	}
	return json.Marshal(out)
}

// encodeComponentMap encodes every registered component type e has, keyed
// by component key and pruned against its defaults. Walking the registry
// costs one lookup per registered type; Serialize is a tool path, not a
// per-tick one.
func encodeComponentMap(world *ecs.World, e ecs.Entity, refs Refs) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	var errs []error
	for c := range Components() {
		v := world.GetCompOrNil(e, c.RuntimeID)
		if v == nil {
			continue
		}
		data, err := EncodeComponent(world, c, v, refs)
		if err == nil {
			// Files hold only what differs from the defaults.
			data, err = c.Schema.Prune(data)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("component %s: %w", c.Key(), err))
			continue
		}
		out[c.Key()] = data
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

// ComponentError is a value of one component that does not conform to its
// schema, as [CheckComponents] reports it. Its text is
// "component <Key>: <Err>".
type ComponentError struct {
	Key string // component key, "Name" or "group.Name"
	Err error  // what is wrong, starting with the JSON path ("$.X: ...")
}

func (e *ComponentError) Error() string { return "component " + e.Key + ": " + e.Err.Error() }

// Unwrap returns Err.
func (e *ComponentError) Unwrap() error { return e.Err }

// CheckComponents verifies the components of one object: every key names a
// registered component type (see [RegisterComponent]) whose value conforms
// to its schema, or a data-only one (see [RegisterDataOnly]; its value is
// checked against its GOD schema). An object may hold any set of them. All
// problems are reported, in key order; a value error is a [*ComponentError].
func CheckComponents(raw map[string]json.RawMessage) error {
	var errs []error
	for _, k := range sortedKeys(raw) {
		if c, ok := registeredComponent(k); ok {
			if err := c.Schema.Validate(raw[k]); err != nil {
				errs = append(errs, &ComponentError{Key: k, Err: err})
			}
			continue
		}
		if err, ok := checkDataOnly(k, raw[k]); ok {
			if err != nil {
				errs = append(errs, err)
			}
			continue
		}
		errs = append(errs, fmt.Errorf("component %s is not registered", k))
	}
	return errors.Join(errs...)
}

// ObjectComponents returns the registered component types among keys,
// sorted by key, each once. Keys that name no registered type (data-only or
// unknown ones) are left out; [CheckComponents] reports the unknown ones.
func ObjectComponents(keys iter.Seq[string]) []ComponentSchema {
	sorted := slices.Compact(slices.Sorted(keys))
	out := make([]ComponentSchema, 0, len(sorted))
	for _, k := range sorted {
		if c, ok := registeredComponent(k); ok {
			out = append(out, c)
		}
	}
	return out
}

// registeredComponent returns the component type registered as key.
func registeredComponent(key string) (ComponentSchema, bool) {
	group, name := SplitKey(key)
	return LookupComponent(group, name)
}

// DecodeFunc returns a Component.Decode for component type T.
func DecodeFunc[T any]() func(json.RawMessage) (any, error) {
	return func(raw json.RawMessage) (any, error) {
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return v, nil
	}
}
