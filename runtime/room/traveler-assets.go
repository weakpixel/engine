package room

import (
	"reflect"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/assetkind"
	"github.com/weakpixel/engine/runtime/god"
)

// holdTravelerAssets makes a new director scope the owner of every asset
// the travelers' components use, then releases the previous one. A
// traveler placed by a room resolved its art into that room's
// scope, so without this its sprite, clip or effect would unload with the
// room it leaves. It runs once per swap, before the old room unloads.
func (r *Rooms) holdTravelerAssets(travelers []ecs.Entity) {
	srv := r.e.Assets()
	sc := srv.NewScope("room/travelers")
	for _, en := range travelers {
		for c := range god.Components() {
			kinds := assetKinds(c.Schema, nil)
			if len(kinds) == 0 {
				continue
			}
			v := r.w.GetCompOrNil(en, c.RuntimeID)
			if v == nil {
				continue
			}
			holdHandles(srv, sc, kinds, reflect.ValueOf(v))
		}
	}
	if r.held != nil {
		r.held.Release()
	}
	r.held = sc
}

// assetKinds appends the asset kinds the schema s names anywhere in its
// properties, items and maps.
func assetKinds(s *god.TypeSchema, dst []assetkind.Kind) []assetkind.Kind {
	if s == nil {
		return dst
	}
	if s.XAsset != "" {
		if k, ok := assetkind.Lookup(s.XAsset); ok {
			dst = append(dst, k)
		}
	}
	for _, p := range s.Properties {
		dst = assetKinds(p, dst)
	}
	dst = assetKinds(s.Items, dst)
	return assetKinds(s.AdditionalProperties, dst)
}

// maxHoldDepth bounds the walk through nested values.
const maxHoldDepth = 8

// holdHandles walks v (a component pointer) and loads into sc every value
// that one of kinds recognizes as a loaded handle. Loading a loaded key
// returns the same handle and only adds sc as an owner.
func holdHandles(srv *asset.Server, sc *asset.Scope, kinds []assetkind.Kind, v reflect.Value) {
	var walk func(v reflect.Value, depth int)
	walk = func(v reflect.Value, depth int) {
		if depth > maxHoldDepth || !v.IsValid() {
			return
		}
		switch v.Kind() {
		case reflect.Pointer, reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem(), depth+1)
			}
			return
		case reflect.Slice, reflect.Array:
			for i := range v.Len() {
				walk(v.Index(i), depth+1)
			}
			return
		case reflect.Map:
			for it := v.MapRange(); it.Next(); {
				walk(it.Value(), depth+1)
			}
			return
		case reflect.Struct:
		default:
			return
		}
		if v.CanInterface() {
			for _, k := range kinds {
				if key, ok := k.Key(srv, v.Interface()); ok {
					if key != (asset.Key{}) {
						k.Load(sc, key.String())
					}
					return
				}
			}
		}
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				walk(v.Field(i), depth+1)
			}
		}
	}
	walk(v, 0)
}
