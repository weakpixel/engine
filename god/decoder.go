package god

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/weakpixel/ecs"
)

// Decoder reads a document ahead of the moment its objects are created, in
// small steps, so that a host can spread the work over several ticks:
//
//	d, err := god.NewDecoder(world, r)
//	for d.Next() { ... } // now or over the next ticks
//	objs, err := d.Spawn(nil, nil)
//
// Reading the JSON is nearly all of what [Deserialize] costs; creating the
// entities is little. Until Spawn nothing exists in the World. Next resolves
// prefabs and asset keys, through the World's PrefabSource and AssetResolver
// of that moment, so assets start loading before the objects exist.
//
// A Decoder is for one Spawn and for the goroutine of the World.
type Decoder struct {
	world *ecs.World
	insts []instance
	// flat are the objects of the entries checked so far, prefab instances
	// expanded.
	flat []decodingObject
	// checked and decoded count the entries that are checked and expanded,
	// and the objects whose components are decoded: the two halves of the
	// work, one after the other, because a document with a bad object
	// decodes none.
	checked, decoded int
	// seen are the objects by id, to find duplicates.
	seen map[string]int
	// entryErrs are the problems of whole entries and checkErrs those of
	// their objects; the first come first in the error.
	entryErrs, checkErrs []error
	spawned              bool
}

// decodingObject is an object on its way from JSON to components.
type decodingObject struct {
	flatInstance
	values []decodingComponent
}

// decodingComponent is a component on its way from JSON to a Go value.
type decodingComponent struct {
	checkedValue
	// value is the decoded component, or err why it has none. A component
	// with entity references has neither before Spawn, since the entities
	// do not exist.
	value any
	err   error
}

// NewDecoder reads the document r (see [Deserialize] for its form) and
// returns a Decoder of its objects. The error is for a document that is not
// one; problems of the objects come from [Decoder.Spawn].
func NewDecoder(world *ecs.World, r io.Reader) (*Decoder, error) {
	insts, _, err := readDocument(r)
	if err != nil {
		return nil, err
	}
	return &Decoder{world: world, insts: insts, flat: make([]decodingObject, 0, len(insts)), seen: make(map[string]int, len(insts))}, nil
}

// Next does the next piece of work, which is about half of one object, and
// reports whether more is left.
func (d *Decoder) Next() bool {
	switch {
	case d.checked < len(d.insts):
		d.checkEntry(d.checked, d.insts[d.checked])
		d.checked++
	case !d.failed() && d.decoded < len(d.flat):
		d.decodeObject(&d.flat[d.decoded])
		d.decoded++
	}
	return d.checked < len(d.insts) || !d.failed() && d.decoded < len(d.flat)
}

func (d *Decoder) failed() bool { return len(d.entryErrs)+len(d.checkErrs) > 0 }

// checkEntry checks entry i and makes plain objects of it: an instance of a
// prefab gives one for each object of the prefab.
func (d *Decoder) checkEntry(i int, in instance) {
	fail := func(err error) { d.entryErrs = append(d.entryErrs, fmt.Errorf("objects[%d]: %w", i, err)) }
	if err := checkAuthoredID(in.ID); err != nil {
		fail(err)
	}
	if err := checkNoClass(in); err != nil {
		fail(err)
		return
	}
	if in.Prefab == "" {
		if in.Children != nil {
			fail(errors.New("\"children\" needs a \"prefab\""))
		}
		d.checkObject(flatInstance{instance: in, origin: i})
		return
	}
	objs, err := expandInstance(d.world, in)
	if err != nil {
		fail(err)
		return
	}
	for _, o := range objs {
		d.checkObject(flatInstance{
			instance: instance{ID: o.ID, Prefab: in.Prefab, Components: o.Components},
			part:     o.Part, origin: i,
		})
	}
}

// checkObject checks the components and the id of f and adds it.
func (d *Decoder) checkObject(f flatInstance) {
	values, err := checkObjectComponents(f.Components)
	if err != nil {
		d.checkErrs = append(d.checkErrs, fmt.Errorf("%s: %w", f.label(), err))
	}
	o := decodingObject{flatInstance: f, values: make([]decodingComponent, len(values))}
	for i, v := range values {
		o.values[i].checkedValue = v
	}
	if f.ID != "" {
		if first, dup := d.seen[f.ID]; dup {
			d.checkErrs = append(d.checkErrs, fmt.Errorf("%s: duplicate id %q (first used by %s)", f.label(), f.ID, d.flat[first].label()))
		} else {
			d.seen[f.ID] = len(d.flat)
		}
	}
	d.flat = append(d.flat, o)
}

// decodeObject decodes the components of o that do not refer to entities.
func (d *Decoder) decodeObject(o *decodingObject) {
	assets := worldAssetResolver(d.world)
	for i := range o.values {
		if v := &o.values[i]; !hasEntityRef(v.c.Schema) {
			v.value, v.err = v.decode(assets, nil)
		}
	}
}

// Spawn does the work that is left and creates the objects, with the result
// and the errors of [DeserializeWith]. An entry of the document for which
// skip returns true is left out, as if the document did not have it; a nil
// skip leaves out none.
//
// It panics with "god: Decoder.Spawn called twice" on a second call.
func (d *Decoder) Spawn(skip func(entry int) bool, existing map[string]ecs.Entity) ([]Object, error) {
	if d.spawned {
		panic("god: Decoder.Spawn called twice")
	}
	for d.Next() {
	}
	d.spawned = true
	if err := errors.Join(append(d.entryErrs, d.checkErrs...)...); err != nil {
		return nil, err
	}

	// One entity per object first (a prefab instance's with its tag), so
	// that references, which may point forward, resolve.
	flat := d.flat
	if skip != nil {
		flat = nil
		for _, f := range d.flat {
			if !skip(f.origin) {
				flat = append(flat, f)
			}
		}
	}
	objs := make([]Object, len(flat))
	for i, f := range flat {
		var e ecs.Entity
		if f.Prefab != "" {
			e = d.world.NewEntity(prefabPartTag(f.Prefab, f.part))
		} else {
			e = d.world.NewEntity()
		}
		objs[i] = Object{ID: f.ID, Prefab: f.Prefab, Part: f.part, Entity: e}
	}
	refs := objectRefsWith(objs, existing)
	var errs []error
	for i := range flat {
		values, err := flat[i].components(worldAssetResolver(d.world), refs)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", flat[i].label(), err))
			continue
		}
		d.world.SetComp(objs[i].Entity, values...)
	}
	if err := errors.Join(errs...); err != nil {
		for _, o := range objs {
			d.world.DeleteEntity(o.Entity)
		}
		return nil, err
	}
	return objs, nil
}

// components returns the components of the decoded object o, those with
// entity references decoded with refs.
func (o *decodingObject) components(assets AssetResolver, refs Refs) ([]any, error) {
	values := make([]any, 0, len(o.values))
	var errs []error
	for _, v := range o.values {
		if hasEntityRef(v.c.Schema) {
			v.value, v.err = v.decode(assets, refs)
		}
		if v.err != nil {
			errs = append(errs, fmt.Errorf("component %s: %w", v.c.Key(), v.err))
			continue
		}
		values = append(values, v.value)
	}
	return values, errors.Join(errs...)
}

// checkObjectComponents is [CheckComponents] that also returns the values of
// the registered components, in key order, ready to decode. Data-only
// components (see [RegisterDataOnly]) have no Go type and are left out.
func checkObjectComponents(raw map[string]json.RawMessage) ([]checkedValue, error) {
	values := make([]checkedValue, 0, len(raw))
	var errs []error
	for _, k := range sortedKeys(raw) {
		c, ok := registeredComponent(k)
		if !ok {
			if err := checkUnregistered(k, raw[k]); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		v, err := checkValue(c, raw[k])
		if err != nil {
			errs = append(errs, &ComponentError{Key: k, Err: err})
			continue
		}
		values = append(values, v)
	}
	return values, errors.Join(errs...)
}
