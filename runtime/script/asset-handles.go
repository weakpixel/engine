package script

import (
	"fmt"
	"reflect"
	"unsafe"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
)

// handleType is an asset handle type in scripts: one per gfx handle type
// (gfx.SpriteHandle is Sprite), an inline value that holds the handle, so
// reading, comparing and assigning handles allocates nothing. The zero
// handle reads as nil.
type handleType struct {
	// Type is the script type; its name is the handle's asset name
	// (Sprite, Sound, Prefab, ...).
	Type *goscript.Type
	// Kind is the asset kind its keys load as (assetkind.Lookup).
	Kind string
	// RType is the Go handle type, a struct{ asset.Ref }.
	RType reflect.Type
}

// handleTypes are the asset handle types scripts know, in the order the
// guide lists them. The types are process-wide: their hooks hold no state.
var handleTypes = []*handleType{
	newHandleType[gfx.SpriteHandle]("Sprite", "sprite"),
	newHandleType[gfx.FontHandle]("Font", "font"),
	newHandleType[gfx.ClipHandle]("Clip", "clip"),
	newHandleType[gfx.ShaderHandle]("Shader", "shader"),
	newHandleType[gfx.SoundHandle]("Sound", "runtime/sound"),
	newHandleType[gfx.MusicHandle]("Music", "music"),
	newHandleType[gfx.PrefabHandle]("Prefab", "runtime/prefab"),
	newHandleType[gfx.EffectHandle]("Effect", "effect"),
	newHandleType[gfx.VoiceHandle]("Voice", "voice"),
	newHandleType[gfx.DialogueHandle]("Dialogue", "dialogue"),
	newHandleType[gfx.ScriptHandle]("Script", AssetKindScript),
}

// A handle is copied into and out of the 64 bits of a value as raw memory:
// the asset module keeps the fields of asset.Ref unexported, and the copy
// does not depend on their order, only on the size checked here.
func newHandleType[H any](name, kind string) *handleType {
	rt := reflect.TypeFor[H]()
	if rt.Size() != 8 || unsafe.Sizeof(asset.Ref{}) != 8 {
		panic(fmt.Sprintf("script: handle %s is %d bytes, not the 8 an inline value holds", rt, rt.Size()))
	}
	t := &goscript.Type{Name: name, Inline: true}
	t.String = func(v goscript.Value) string {
		bits, _ := t.Bits(v)
		return fmt.Sprintf("%s(%d)", name, refOfBits(bits).Index())
	}
	return &handleType{Type: t, Kind: kind, RType: rt}
}

// handleTypeOf returns the handle type of the Go type rt, nil when rt is
// no asset handle.
func handleTypeOf(rt reflect.Type) *handleType {
	for _, h := range handleTypes {
		if h.RType == rt {
			return h
		}
	}
	return nil
}

// handleTypeNamed returns the handle type with the script name, nil when
// there is none.
func handleTypeNamed(name string) *handleType {
	for _, h := range handleTypes {
		if h.Type.Name == name {
			return h
		}
	}
	return nil
}

// value returns the handle stored at p (a handle of the type's RType) as
// a script value; the zero handle is nil.
func (h *handleType) value(p unsafe.Pointer) goscript.Value {
	if (*asset.Ref)(p).IsZero() {
		return goscript.Value{}
	}
	return h.Type.Make(*(*uint64)(p))
}

// refValue returns r as a value of the type; the zero Ref is nil.
func (h *handleType) refValue(r asset.Ref) goscript.Value {
	return h.value(unsafe.Pointer(&r))
}

// asRef returns the handle v holds, and true when v is a value of the
// type or nil (the zero Ref).
func (h *handleType) asRef(v goscript.Value) (asset.Ref, bool) {
	if v.IsNil() {
		return asset.Ref{}, true
	}
	bits, ok := h.Type.Bits(v)
	if !ok {
		return asset.Ref{}, false
	}
	return refOfBits(bits), true
}

func refOfBits(bits uint64) asset.Ref {
	return *(*asset.Ref)(unsafe.Pointer(&bits))
}

// handleField is the field access of a handle field at offset off of st.
func handleField(h *handleType, at func(vm *goscript.VM, v goscript.Value) (unsafe.Pointer, uint32, error), setErr func(x goscript.Value, want string) error) goscript.Field {
	return goscript.Field{
		Get: func(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
			p, _, err := at(vm, v)
			if err != nil {
				return goscript.Value{}, err
			}
			return h.value(p), nil
		},
		Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
			p, _, err := at(vm, v)
			if err != nil {
				return v, err
			}
			r, ok := h.asRef(x)
			if !ok {
				return v, setErr(x, h.Type.Name)
			}
			*(*asset.Ref)(p) = r
			return v, nil
		},
	}
}

// addHandleTypes names the handle types in env.
func addHandleTypes(env *goscript.Env) {
	for _, h := range handleTypes {
		env.Type(h.Type)
	}
}
