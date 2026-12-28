package script

import (
	"fmt"
	"reflect"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/assetkind"
)

// assetKey is an asset key of one handle type, the key of
// Runtime.keyAssets. A struct of a pointer and a string, so a lookup with
// a key a script passes builds no string and allocates nothing.
type assetKey struct {
	h   *handleType
	key string
}

// paramAsset returns the handle of the asset key for an asset parameter of
// type t, as a script value.
func (rt *Runtime) paramAsset(t ParamType, key string) (goscript.Value, error) {
	h := handleTypeNamed(string(t))
	if h == nil {
		return goscript.Value{}, fmt.Errorf("%s is no asset type", t)
	}
	r, err := rt.keyAsset(h, key)
	if err != nil {
		return goscript.Value{}, err
	}
	return h.refValue(r), nil
}

// keyAsset returns the asset of handle type h with the key, for an asset
// parameter or a key passed to an exported function. The runtime loads
// each key once, into its own scope, and keeps it loaded while it lives,
// so a later call, a reload of the script or another entity finds the
// same handle with one map lookup.
func (rt *Runtime) keyAsset(h *handleType, key string) (asset.Ref, error) {
	if r, ok := rt.keyAssets[assetKey{h, key}]; ok {
		return r, nil
	}
	if rt.keyScope == nil {
		rt.keyScope = rt.engine.Assets().NewScope("script/keys")
	}
	r, err := loadKey(rt.keyScope, h, key)
	if err != nil {
		return asset.Ref{}, err
	}
	if rt.keyAssets == nil {
		rt.keyAssets = map[assetKey]asset.Ref{}
	}
	rt.keyAssets[assetKey{h, key}] = r
	return r, nil
}

// loadKey loads key as an asset of handle type h into sc, through the
// asset kind of h.
func loadKey(sc *asset.Scope, h *handleType, key string) (asset.Ref, error) {
	kind, ok := assetkind.Lookup(h.Kind)
	if !ok {
		return asset.Ref{}, fmt.Errorf("asset kind %s is not registered: the game does not link the package that loads %s assets", h.Kind, h.Type.Name)
	}
	loaded, err := loadKind(kind, sc, key)
	if err != nil {
		return asset.Ref{}, err
	}
	v := reflect.ValueOf(loaded)
	if v.Type() != h.RType {
		return asset.Ref{}, fmt.Errorf("asset kind %s loads %s, not %s", h.Kind, v.Type(), h.RType)
	}
	// Each handle type is struct{ asset.Ref } (checked by newHandleType).
	return v.Field(0).Interface().(asset.Ref), nil
}

// loadKind calls kind.Load, which may panic like asset.Load (a malformed
// key), and returns the panic as an error.
func loadKind(kind assetkind.Kind, sc *asset.Scope, key string) (h any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("load %q: %v", key, r)
		}
	}()
	return kind.Load(sc, key), nil
}
