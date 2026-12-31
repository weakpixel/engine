package bridge

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
)

// create answers "create" with a new object at the center of the view: one
// made from the preset m.Preset (or with only a Transform), or, with
// m.Prefab, an instance of that prefab.
func (b *Bridge) create(m inbound) {
	at := b.Engine().Camera().Pos
	if m.At != nil {
		at = b.windowPoint(*m.At)
	}
	if m.Prefab != "" {
		b.createInstance(m.Prefab, at)
		return
	}
	if b.Document() == nil {
		b.sendError(fmt.Errorf("create %s: no document is open", m.Preset))
		return
	}
	obj, err := b.presetObject(m.Preset, at)
	if err == nil {
		obj, err = b.attachToRoot(obj, b.SnapNew(at))
	}
	if err != nil {
		b.sendError(fmt.Errorf("create %s: %w", m.Preset, err))
		return
	}
	b.sendCreate("create "+m.Preset, obj)
}

// presetObject builds the document JSON of a new object at pos made from
// the preset key ("" for none): a Transform, then the preset's features
// and start values (god.FeatureCatalog.Apply). Its id is
// "<preset name>-<n>", else "object-<n>".
func (b *Bridge) presetObject(key string, pos gfx.Vec2) (json.RawMessage, error) {
	comps := map[string]json.RawMessage{editor.TransformKey: json.RawMessage(`{}`)}
	name := "object"
	if key != "" {
		p, ok := lookupPreset(key)
		if !ok {
			return nil, fmt.Errorf("unknown preset %q", key)
		}
		var err error
		if comps, err = god.RegisteredFeatures().Apply(comps, p); err != nil {
			return nil, err
		}
		name = p.Name
	}
	return b.newObject(name, comps, pos)
}

// lookupPreset returns the registered preset key.
func lookupPreset(key string) (god.Preset, bool) {
	for p := range god.Presets() {
		if p.Key() == key {
			return p, true
		}
	}
	return god.Preset{}, false
}

// assetField answers "assetField" (a file dropped on an inspector field)
// with the key to write into the field: the field must take the file's kind
// ([fileformat.FieldFiles]), by name or, for a plain *.json or *.xml, by
// content. A file with parts becomes one of them, as for drops on the canvas
// (see [Bridge.assetKey]).
func (b *Bridge) assetField(m inbound) {
	key, err := b.fieldKey(m)
	if err != nil {
		b.sendError(fmt.Errorf("drop %s on %s: %w", m.Path, strings.Join(m.Field, "."), err))
		return
	}
	b.send(fieldMsg{Type: "field", Room: b.OpenRoom(), ID: m.ID, Field: m.Field, Value: key})
}

func (b *Bridge) fieldKey(m inbound) (string, error) {
	if b.Document() == nil {
		return "", fmt.Errorf("no document is open")
	}
	field, err := b.fieldSchema(m.ID, m.Field)
	if err != nil {
		return "", err
	}
	if field.Format != formatAsset {
		return "", fmt.Errorf("not an asset field")
	}
	kind, err := b.fileKind(m.Path)
	if err != nil {
		return "", err
	}
	if !slices.Contains(fileformat.FieldFiles(field.XAsset), kind) {
		if kind == fileformat.KindUnknown {
			return "", fmt.Errorf("the field takes a %s, the file is of no known kind", field.XAsset)
		}
		return "", fmt.Errorf("the field takes a %s, the file is of kind %s", field.XAsset, kind)
	}
	return b.assetKey(field.XAsset, m.Path)
}

// fieldSchema is the TypeSchema at path (component key, then property
// names) of object id.
func (b *Bridge) fieldSchema(id string, path []string) (*god.TypeSchema, error) {
	if len(path) == 0 {
		return nil, fmt.Errorf("no field")
	}
	for _, o := range b.Document().Objects() {
		if o.ID != id {
			continue
		}
		// A data-only component is one only a GOD file names (see
		// god.RegisterDataOnly).
		key, ts := path[0], componentSchema(path[0])
		if ts == nil {
			return nil, fmt.Errorf("%s is not a registered component", key)
		}
		if key == behaviorKey && len(path) == 3 && path[1] == "Params" {
			// The parameters are the script's, not the component's.
			return b.paramSchema(o.Entity, path[2])
		}
		for _, p := range path[1:] {
			if ts == nil || ts.Properties[p] == nil {
				return nil, fmt.Errorf("%s has no field %s", key, strings.Join(path[1:], "."))
			}
			ts = ts.Properties[p]
		}
		return ts, nil
	}
	return nil, fmt.Errorf("no object with id %q", id)
}
