package assetchange

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/weakpixel/engine/formats/animfile"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/fxfile"
)

// CompareText compares two valid authored asset documents. key selects the
// adapter by suffix or content: .prefab.json, .anim.json or .fx.json, or a
// plain .json with one of those document shapes. Formatting and JSON
// object-key order do not affect the result.
func CompareText(key string, old, next []byte) (Set, error) {
	kind := fileformat.KindOfData(key, old)
	if nextKind := fileformat.KindOfData(key, next); kind == fileformat.KindUnknown || nextKind != kind {
		return Set{}, fmt.Errorf("assetchange: cannot identify a consistent asset kind for %q", key)
	}
	if bytes.Equal(old, next) {
		return Set{}, nil
	}
	switch kind {
	case fileformat.KindPrefab:

		return comparePrefab(old, next)
	case fileformat.KindAnim:

		return compareAnim(old, next)
	case fileformat.KindEffect:

		return compareEffect(old, next)
	default:
		return Set{}, fmt.Errorf("assetchange: unsupported asset kind %q for %q", kind, key)
	}
}

type prefabDoc struct {
	Name    string         `json:"name"`
	Layer   string         `json:"layer"`
	Objects []prefabObject `json:"objects"`
}

type prefabObject struct {
	ID         string                     `json:"id"`
	Prefab     string                     `json:"prefab"`
	Components map[string]json.RawMessage `json:"components"`
	Group      json.RawMessage            `json:"group"`
	Class      json.RawMessage            `json:"class"`
}

func decodePrefab(data []byte) (prefabDoc, error) {
	var f prefabDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return prefabDoc{}, fmt.Errorf("prefab: %w", err)
	}
	return f, nil
}

func comparePrefab(old, next []byte) (Set, error) {
	a, err := decodePrefab(old)
	if err != nil {
		return Set{}, err
	}
	b, err := decodePrefab(next)
	if err != nil {
		return Set{}, err
	}
	var out Set
	if a.Name != b.Name || !semanticEqual(a.Layer, b.Layer) {
		out.Kind |= Metadata
	}
	if len(a.Objects) != len(b.Objects) {
		out.Kind |= Topology
	}
	for i := 0; i < len(a.Objects) && i < len(b.Objects); i++ {
		x, y := a.Objects[i], b.Objects[i]
		var kind Kind
		if x.ID != y.ID {
			kind |= Topology
		}
		if x.Prefab != y.Prefab {
			kind |= References | Topology
		}
		if !semanticEqual(x.Group, y.Group) || !semanticEqual(x.Class, y.Class) {
			kind |= Metadata
		}
		if !semanticEqual(x.Components, y.Components) {
			kind |= Content
		}
		out.add(fmt.Sprintf("objects[%d]", i), kind)
	}
	if out.Kind == 0 {
		return Set{}, nil
	}
	return out, nil
}

func compareAnim(old, next []byte) (Set, error) {
	a, err := animfile.Decode(old)
	if err != nil {
		return Set{}, fmt.Errorf("animation: %w", err)
	}
	b, err := animfile.Decode(next)
	if err != nil {
		return Set{}, fmt.Errorf("animation: %w", err)
	}
	var out Set
	if a.Sheet != b.Sheet {
		out.Kind |= References
	}
	if !semanticEqual(a.Pivot, b.Pivot) || !semanticEqual(a.Body, b.Body) {
		out.Kind |= Geometry
	}
	if a.DefaultClip != b.DefaultClip {
		out.Kind |= Playback
	}
	for i := 0; i < len(a.Clips) || i < len(b.Clips); i++ {
		if i >= len(a.Clips) || i >= len(b.Clips) || a.Clips[i].Name != b.Clips[i].Name {
			out.Kind |= Topology
			continue
		}
		name := "clips." + a.Clips[i].Name
		x, y := a.Clips[i].Clip, b.Clips[i].Clip
		var kind Kind
		if x.Loop != nil && y.Loop != nil && *x.Loop != *y.Loop || (x.Loop == nil) != (y.Loop == nil) ||
			x.FPS != nil && y.FPS != nil && *x.FPS != *y.FPS || (x.FPS == nil) != (y.FPS == nil) ||
			x.Speed != nil && y.Speed != nil && *x.Speed != *y.Speed || (x.Speed == nil) != (y.Speed == nil) ||
			!semanticEqual(x.Durations, y.Durations) {
			kind |= Playback
		}
		if !semanticEqual(x.Pivot, y.Pivot) || !semanticEqual(x.Shapes, y.Shapes) {
			kind |= Geometry
		}
		out.add(name, kind)
	}
	if out.Kind == 0 {
		return Set{}, nil
	}
	return out, nil
}

func compareEffect(old, next []byte) (Set, error) {
	a, err := fxfile.Decode(old)
	if err != nil {
		return Set{}, fmt.Errorf("effect: %w", err)
	}
	b, err := fxfile.Decode(next)
	if err != nil {
		return Set{}, fmt.Errorf("effect: %w", err)
	}
	var out Set
	if len(a.Emitters) != len(b.Emitters) {
		out.Kind |= Topology
	}
	for i := 0; i < len(a.Emitters) && i < len(b.Emitters); i++ {
		x, y := a.Emitters[i], b.Emitters[i]
		var kind Kind
		if x.Name != y.Name {
			kind |= Metadata
		}
		if x.Sprite != y.Sprite || x.Shader != y.Shader {
			kind |= References
		}
		if x.Duration != y.Duration || x.Loop != y.Loop || x.Burst != y.Burst || x.Max != y.Max || x.Shape != y.Shape || x.ShapeSize != y.ShapeSize {
			kind |= Restart
		}
		if x.Layer != y.Layer || x.Params != y.Params || x.Blend != y.Blend || x.Color != y.Color || x.EndColor != y.EndColor || x.Scale != y.Scale || x.EndScale != y.EndScale {
			kind |= Visual
		}
		if x.Rate != y.Rate || x.FadeIn != y.FadeIn || x.FadeOut != y.FadeOut || x.LifeMin != y.LifeMin || x.LifeMax != y.LifeMax || x.Angle != y.Angle || x.Spread != y.Spread || x.SpeedMin != y.SpeedMin || x.SpeedMax != y.SpeedMax || x.Gravity != y.Gravity || x.Drag != y.Drag || x.SpinMin != y.SpinMin || x.SpinMax != y.SpinMax || x.RandomRotation != y.RandomRotation || x.Local != y.Local {
			kind |= Simulation
		}
		out.add(fmt.Sprintf("emitters[%d]", i), kind)
	}
	if out.Kind == 0 {
		return Set{}, nil
	}
	return out, nil
}

func semanticEqual(a, b any) bool {
	normalize := func(v any) (any, error) {
		data, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		var out any
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		return out, nil
	}
	x, xerr := normalize(a)
	y, yerr := normalize(b)
	return xerr == nil && yerr == nil && reflect.DeepEqual(x, y)
}
