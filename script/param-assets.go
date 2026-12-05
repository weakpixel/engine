package script

import (
	"fmt"
	"reflect"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/assetkind"
	"github.com/weakpixel/engine/goscript"
)

// paramAsset returns the handle of the asset key for an asset parameter of
// type t, as a script value. The runtime loads each key once, into its own
// scope, and keeps it loaded while it lives, so a reload of the script or
// another entity with the same override finds the same handle.
func (rt *Runtime) paramAsset(t ParamType, key string) (goscript.Value, error) {
	h := handleTypeNamed(string(t))
	if h == nil {
		return goscript.Value{}, fmt.Errorf("%s is no asset type", t)
	}
	id := h.Kind + "\x00" + key
	if r, ok := rt.paramAssets[id]; ok {
		return h.refValue(r), nil
	}
	kind, ok := assetkind.Lookup(h.Kind)
	if !ok {
		return goscript.Value{}, fmt.Errorf("asset kind %s is not registered: the game does not link the package that loads %s assets", h.Kind, t)
	}
	if rt.paramScope == nil {
		rt.paramScope = rt.engine.Assets().NewScope("script/params")
	}
	loaded, err := loadKind(kind, rt.paramScope, key)
	if err != nil {
		return goscript.Value{}, err
	}
	v := reflect.ValueOf(loaded)
	if v.Type() != h.RType {
		return goscript.Value{}, fmt.Errorf("asset kind %s loads %s, not %s", h.Kind, v.Type(), h.RType)
	}
	// Each handle type is struct{ asset.Ref } (checked by newHandleType).
	r := v.Field(0).Interface().(asset.Ref)
	if rt.paramAssets == nil {
		rt.paramAssets = map[string]asset.Ref{}
	}
	rt.paramAssets[id] = r
	return h.refValue(r), nil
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
