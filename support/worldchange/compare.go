package worldchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/internal/worlddocs"
)

// CompareText decodes and compares two complete world documents. Formatting
// and JSON object-key order do not affect the result. Both documents must be
// valid, including every room.
func CompareText(old, next []byte) (Set, error) {
	if bytes.Equal(old, next) {
		return Set{}, nil
	}
	before, err := decode(old)
	if err != nil {
		return Set{}, fmt.Errorf("worldchange: old world: %w", err)
	}
	after, err := decode(next)
	if err != nil {
		return Set{}, fmt.Errorf("worldchange: new world: %w", err)
	}
	return Compare(before, after)
}

// Compare compares two decoded world documents. Rooms may be invalid, so that
// an editor can follow the edits that repair one: a room that differs and
// does not decode in one of the documents counts as changed in every part. It
// returns an error only for a nil document.
//
// Cost: it decodes the rooms whose text differs, and no others; one that the
// running engine has decoded from the same File is not decoded again.
func Compare(old, next *worldfile.File) (Set, error) {
	if old == nil || next == nil {
		return Set{}, fmt.Errorf("nil world document")
	}
	out := Set{Rooms: map[string]RoomChange{}}

	if metadata(old, next) {
		out.Kind |= Metadata
	}
	if !sameLayerTopology(old.Layers, next.Layers) {
		out.Kind |= LayerTopology
		markAll(&out, next, LayerTopology)
	}
	if layerPresentationChanged(old.Layers, next.Layers) {
		out.Kind |= LayerPresentation
		markAll(&out, next, LayerPresentation)
	}
	if layerBandChanged(old.Layers, next.Layers) {
		out.Kind |= LayerBand
		markAll(&out, next, LayerBand)
	}
	if layerMapChanged(old, next) {
		markAll(&out, next, RoomGeometry)
	}
	if screenChanged(old.Layers, next.Layers) {
		markAll(&out, next, RoomObjects)
	}
	if !jsonEqual(old.Tilesets, next.Tilesets) {
		markAll(&out, next, RoomGeometry)
	}

	before := roomRefs(old)
	after := roomRefs(next)
	for id := range before {
		if _, ok := after[id]; !ok {
			out.Kind |= RoomTopology
			out.Rooms[id] = RoomChange{Kind: RoomTopology}
		}
	}
	for id, ref := range after {
		if _, ok := before[id]; !ok {
			out.Kind |= RoomTopology
			out.Rooms[id] = RoomChange{Kind: RoomTopology | RoomGeometry | RoomTiles | RoomObjects}
			continue
		}
		// The room's own change comes on top of what the world's layers
		// already changed for it.
		rc := out.Rooms[id]
		rc.Kind |= changeOfRoom(old, next, before[id], ref)
		if rc.Kind != 0 {
			out.Rooms[id] = rc
		}
	}
	if len(out.Rooms) == 0 {
		out.Rooms = nil
	}
	return out, nil
}

// changeOfRoom returns what differs between two versions of a room.
func changeOfRoom(old, next *worldfile.File, before, after worldfile.RoomRef) Kind {
	if bytes.Equal(before.Raw, after.Raw) {
		return 0
	}
	b, berr := worlddocs.Room(old, before.ID)
	a, aerr := worlddocs.Room(next, after.ID)
	if berr != nil || aerr != nil {
		return RoomPlacement | RoomGeometry | RoomTiles | RoomObjects
	}
	return compareRoom(b, a).Kind
}

func decode(data []byte) (*worldfile.File, error) {
	f, err := worldfile.Decode(data)
	if err != nil {
		return nil, err
	}
	if err := worldfile.Validate(data); err != nil {
		return nil, err
	}
	return f, nil
}

func metadata(a, b *worldfile.File) bool {
	return a.Format != b.Format || a.Version != b.Version || a.Name != b.Name ||
		a.DefaultRoom != b.DefaultRoom || a.TileSize != b.TileSize ||
		a.Borders != b.Borders || a.Script != b.Script || !jsonEqual(a.Camera, b.Camera) ||
		!jsonEqual(a.Props, b.Props) || !jsonEqual(a.Editor, b.Editor)
}

func sameLayerTopology(a, b []worldfile.Layer) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Kind != b[i].Kind {
			return false
		}
	}
	return true
}

func layerPresentationChanged(a, b []worldfile.Layer) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			continue
		}
		if !jsonEqual(a[i].Effect, b[i].Effect) || a[i].EffectFrom != b[i].EffectFrom {
			return true
		}
	}
	return false
}

func layerBandChanged(a, b []worldfile.Layer) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID == b[i].ID && (a[i].YSort != b[i].YSort || a[i].IsVisible() != b[i].IsVisible()) {
			return true
		}
	}
	return false
}

// screenChanged reports whether a layer starts or stops being fixed to the
// screen, which places the objects on it anew.
func screenChanged(a, b []worldfile.Layer) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID == b[i].ID && a[i].Screen != b[i].Screen {
			return true
		}
	}
	return false
}

// layerMapChanged covers layer fields that affect every room's spawned map,
// while leaving presentation fields to layerPresentationChanged.
func layerMapChanged(a, b *worldfile.File) bool {
	if len(a.Layers) != len(b.Layers) {
		return false
	}
	for i := range a.Layers {
		x, y := a.Layers[i], b.Layers[i]
		if x.ID != y.ID {
			continue
		}
		xp := struct {
			Offset, Parallax, Scroll  worldfile.Vec
			Opacity                   *float64
			Tint, Shader              string
			ShaderParams              [4]float32
			Tilesets                  []string
			Chunked                   *bool
			CollisionCategory, OneWay string
			DataOnly                  bool
			Image                     string
			RepeatX, RepeatY          bool
		}{x.Offset, x.ParallaxOr1(), x.Scroll, x.Opacity, x.Tint, x.Shader, x.ShaderParams, x.Tilesets, x.Chunked, x.CollisionCategory, x.OneWay, x.DataOnly, x.Image, x.RepeatX, x.RepeatY}
		yp := struct {
			Offset, Parallax, Scroll  worldfile.Vec
			Opacity                   *float64
			Tint, Shader              string
			ShaderParams              [4]float32
			Tilesets                  []string
			Chunked                   *bool
			CollisionCategory, OneWay string
			DataOnly                  bool
			Image                     string
			RepeatX, RepeatY          bool
		}{y.Offset, y.ParallaxOr1(), y.Scroll, y.Opacity, y.Tint, y.Shader, y.ShaderParams, y.Tilesets, y.Chunked, y.CollisionCategory, y.OneWay, y.DataOnly, y.Image, y.RepeatX, y.RepeatY}
		if !jsonEqual(xp, yp) {
			return true
		}
	}
	return false
}

func compareRoom(a, b *worldfile.Room) RoomChange {
	var out RoomChange
	if a.Position != b.Position {
		out.Kind |= RoomPlacement
	}
	// Room bounds are editor/world metadata. Spawned tile layers use their
	// own cell geometry; changing the visible room rectangle must not replace
	// an otherwise reusable map.
	if a.Size != b.Size {
		out.Kind |= Metadata
	}
	if !jsonEqual(a.Camera, b.Camera) || a.Borders != b.Borders ||
		!jsonEqual(a.Props, b.Props) {
		out.Kind |= Metadata
	}
	if roomLayerGeometryChanged(a.Layers, b.Layers) {
		out.Kind |= RoomGeometry
	}
	if roomLayerTilesChanged(a.Layers, b.Layers) {
		out.Kind |= RoomTiles
	}
	if !jsonEqual(a.Effects, b.Effects) {
		out.Kind |= LayerPresentation
	}
	if !objectsEqual(a.Objects, b.Objects) {
		out.Kind |= RoomObjects
	}
	return out
}

func roomLayerGeometryChanged(a, b map[string]worldfile.RoomLayer) bool {
	ids := map[string]struct{}{}
	for id := range a {
		ids[id] = struct{}{}
	}
	for id := range b {
		ids[id] = struct{}{}
	}
	for id := range ids {
		x, xok := a[id]
		y, yok := b[id]
		if !xok || !yok {
			return true
		}
		if x.CellOrigin != y.CellOrigin || x.Width != y.Width || x.Height != y.Height || x.Image != y.Image {
			return true
		}
	}
	return false
}

func roomLayerTilesChanged(a, b map[string]worldfile.RoomLayer) bool {
	ids := map[string]struct{}{}
	for id := range a {
		ids[id] = struct{}{}
	}
	for id := range b {
		ids[id] = struct{}{}
	}
	for id := range ids {
		// Cell by cell, not as JSON like the small parts: a room can have
		// tens of thousands of cells, and an editor compares it on every edit.
		if !slices.Equal(a[id].Tiles, b[id].Tiles) {
			return true
		}
	}
	return false
}

func objectsEqual(a, b []worldfile.Object) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Layer != b[i].Layer || a[i].Prefab != b[i].Prefab || !jsonEqual(a[i].Record, b[i].Record) {
			return false
		}
	}
	return true
}

func roomRefs(f *worldfile.File) map[string]worldfile.RoomRef {
	out := make(map[string]worldfile.RoomRef, len(f.Rooms))
	for _, r := range f.Rooms {
		out[r.ID] = r
	}
	return out
}

func markAll(out *Set, f *worldfile.File, kind Kind) {
	for _, r := range f.Rooms {
		rc := out.Rooms[r.ID]
		rc.Kind |= kind
		out.Rooms[r.ID] = rc
	}
}

func jsonEqual(a, b any) bool {
	x, err := json.Marshal(a)
	if err != nil {
		return reflect.DeepEqual(a, b)
	}
	y, err := json.Marshal(b)
	return err == nil && bytes.Equal(x, y)
}
