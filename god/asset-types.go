package god

import (
	"reflect"
	"sync/atomic"
)

// assetHandleTypes is the hook SetAssetHandleTypes installs.
var assetHandleTypes atomic.Pointer[func(kind string) reflect.Type]

// SetAssetHandleTypes installs f, which returns the handle type of an asset
// kind ("sprite": gfx.SpriteHandle), or nil for a kind it does not know.
// With it, [SchemaComponentType] gives a top-level asset property of a
// known kind (format asset, x-asset kind) a field of the handle type tagged
// `json:"-"`, like a generated component, so Deserialize and Serialize
// resolve it through the world's [AssetResolver]; a property of an unknown
// kind, a nested one and a nullable one stay strings holding the key.
//
// Package resolver installs a hook over package assetkind from its init,
// so every program that links it builds the same types. Install it before
// building any component type and do not change it afterwards: types built
// before and after would differ. It is safe for concurrent use.
func SetAssetHandleTypes(f func(kind string) reflect.Type) {
	assetHandleTypes.Store(&f)
}

// assetHandleType returns the handle type of the asset property p, or nil
// when p stays a string: no hook, an unknown kind, a nullable property or a
// handle that is not a struct (assetFieldsOf needs one).
func assetHandleType(p *TypeSchema) reflect.Type {
	if p == nil || p.Format != "asset" || p.XAsset == "" || p.Nullable {
		return nil
	}
	f := assetHandleTypes.Load()
	if f == nil || *f == nil {
		return nil
	}
	h := (*f)(p.XAsset)
	if h == nil || h.Kind() != reflect.Struct {
		return nil
	}
	return h
}
