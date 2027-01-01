package worldmap

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// drawnLayer is the Layer field of one drawn component of an entity.
type drawnLayer struct {
	name  string
	layer *int16
}

// drawnLayers returns the Layer fields of en's drawn components: the ones
// the hierarchy also moves (Sprite, NineSlice, ParallaxPanel, Label,
// ParticleEmitter). The pointers are valid until the next structural change of en.
func drawnLayers(w *ecs.World, en ecs.Entity) []drawnLayer {
	var out []drawnLayer
	if c := ecs.GetCompOrNil[gfx.Sprite](w, en); c != nil {
		out = append(out, drawnLayer{"Sprite", &c.Layer})
	}
	if c := ecs.GetCompOrNil[gfx.NineSlice](w, en); c != nil {
		out = append(out, drawnLayer{"NineSlice", &c.Layer})
	}
	if c := ecs.GetCompOrNil[gfx.ParallaxPanel](w, en); c != nil {
		out = append(out, drawnLayer{"ParallaxPanel", &c.Layer})
	}
	if c := ecs.GetCompOrNil[gfx.Label](w, en); c != nil {
		out = append(out, drawnLayer{"Label", &c.Layer})
	}
	if c := ecs.GetCompOrNil[gfx.ParticleEmitter](w, en); c != nil {
		out = append(out, drawnLayer{"ParticleEmitter", &c.Layer})
	}
	return out
}

// relativeChild reports whether the hierarchy derives en's layers from its
// parent (a hierarchy.Parent with LayerRelative).
func relativeChild(w *ecs.World, en ecs.Entity) bool {
	p := ecs.GetCompOrNil[hierarchy.Parent](w, en)
	return p != nil && p.Local.LayerMode == hierarchy.LayerRelative
}

// ResolveLayers moves the drawn components (Sprite, NineSlice,
// ParallaxPanel, Label, ParticleEmitter) of entity en into the band of the
// world layer id: their authored Layer is a sublayer offset and becomes Base(layer) + offset. A
// LayerRelative child is left alone, because the hierarchy derives its
// layers from its parent. game.Engine.LoadRoom calls it for every spawned
// room object, once, before any system runs. On a layer that is fixed to the
// screen, en gets gfx.ScreenSpace too, also a child and an object that draws
// nothing.
//
// It returns an error, and changes nothing it reports, for an entity that
// draws without a layer ("draws (Sprite) but has no layer") and for each
// offset outside 0..Stride-1. It panics like [LayerTable.Base] for a layer
// id t does not have.
func ResolveLayers(w *ecs.World, en ecs.Entity, t LayerTable, layer string) error {
	if t.Screen(layer) {
		FixToScreen(w, en)
	}
	if relativeChild(w, en) {
		return nil
	}
	fields := drawnLayers(w, en)
	if len(fields) == 0 {
		return nil
	}
	if layer == "" {
		return fmt.Errorf("draws (%s) but has no layer", fields[0].name)
	}
	base := t.Base(layer)
	var errs []error
	for _, f := range fields {
		if *f.layer < 0 || *f.layer >= Stride {
			errs = append(errs, fmt.Errorf("%s.Layer %d is a sublayer offset outside 0..%d", f.name, *f.layer, Stride-1))
			continue
		}
		*f.layer += base
	}
	return errors.Join(errs...)
}

// PlaceInBand moves the drawn components (Sprite, NineSlice, ParallaxPanel,
// Label, ParticleEmitter) of en that are on the render layers 0 to Stride-1
// into the band that starts at base. Other layers, and a LayerRelative child,
// whose layers the hierarchy derives from its parent, stay as they are.
func PlaceInBand(w *ecs.World, en ecs.Entity, base int16) {
	if relativeChild(w, en) {
		return
	}
	for _, f := range drawnLayers(w, en) {
		if *f.layer >= 0 && *f.layer < Stride {
			*f.layer += base
		}
	}
}

// FixToScreen gives en gfx.ScreenSpace, unless it has it.
func FixToScreen(w *ecs.World, en ecs.Entity) {
	if !ecs.HasComp[gfx.ScreenSpace](w, en) {
		ecs.SetComp(w, en, gfx.ScreenSpace{})
	}
}

// Draws reports whether the component key draws on a render layer, which
// [ResolveLayers] moves into the band of the object's world layer.
func Draws(key string) bool {
	switch key {
	case "Sprite", "NineSlice", "ParallaxPanel", "Label", "ParticleEmitter":
		return true
	}
	return false
}

// InRoomSpace reports whether the Transform of the room object en is written
// relative to its room, so that placing the room adds the room's position to
// it. It is false for a child, which follows its hierarchy.Parent, and for an
// object with gfx.ScreenSpace, whose position is in logical screen pixels.
func InRoomSpace(w *ecs.World, en ecs.Entity) bool {
	return !ecs.HasComp[hierarchy.Parent](w, en) && !ecs.HasComp[gfx.ScreenSpace](w, en)
}

// CropToRoom crops what en draws to room, the rectangle of the room it was
// placed in: a gfx.ParallaxPanel; other components draw across the border.
// The zero Rect takes the crop away.
func CropToRoom(w *ecs.World, en ecs.Entity, room gfx.Rect) {
	if p := ecs.GetCompOrNil[gfx.ParallaxPanel](w, en); p != nil {
		p.Room = room
	}
}
