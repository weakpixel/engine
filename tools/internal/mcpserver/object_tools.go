package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/support/jsonedit"
	"github.com/weakpixel/engine/tools/internal/mcp"
	"github.com/weakpixel/engine/formats/worldfile"
)

// transformKey is the component that holds an object's position
// (editor.TransformKey).
const transformKey = "Transform"

// layerKeys are the components that have a render Layer, as in the editor's
// bridge.
var layerKeys = []string{"Sprite", "NineSlice", "ParallaxPanel", "Label", "ParticleEmitter"}

// freshID returns "<base>-<n>" (base lower-cased) with the smallest n >= 1
// that no id in used has, as the editor's bridge does for a new object.
func freshID(base string, used map[string]bool) string {
	base = strings.ToLower(base)
	for n := 1; ; n++ {
		if id := fmt.Sprintf("%s-%d", base, n); !used[id] {
			return id
		}
	}
}

// docIDs is the set of ids of the document's objects.
func docIDs(doc *document) map[string]bool {
	used := map[string]bool{}
	for _, o := range doc.Objects {
		if o.ID != "" {
			used[o.ID] = true
		}
	}
	return used
}

// number is the JSON form of a coordinate.
func number(f float64) json.Number { return json.Number(strconv.FormatFloat(f, 'g', -1, 64)) }

// point is a position as the document writes it.
func point(x, y float64) map[string]any { return map[string]any{"X": number(x), "Y": number(y)} }

// presetComponents returns the components of a new object made from preset
// p (nil for none): a Transform, then the preset's features and components
// ([god.FeatureCatalog.Apply]).
func presetComponents(g *godData, p *god.Preset) (map[string]json.RawMessage, error) {
	comps := map[string]json.RawMessage{transformKey: json.RawMessage(`{}`)}
	if p == nil {
		return comps, nil
	}
	return g.catalog().Apply(comps, *p)
}

// newObject builds the document JSON of a new object made from preset p
// (nil for none): the preset's components ([presetComponents]) with the
// Transform at (x, y) and, when layer is set, that Layer in each drawn
// component. It matches what the editor's bridge writes for a created
// object.
func (t *tools) newObject(g *godData, p *god.Preset, id string, x, y float64, layer *int) (json.RawMessage, error) {
	comps, err := presetComponents(g, p)
	if err != nil {
		return nil, err
	}
	for k, raw := range comps {
		comp := g.compByKey[k]
		if comp == nil {
			return nil, fmt.Errorf("component %s is not in the GOD", k)
		}
		if k != transformKey && (layer == nil || !slices.Contains(layerKeys, k)) {
			continue
		}
		v, err := decodeJSON(raw)
		if err != nil {
			return nil, err
		}
		if k == transformKey {
			v, err = setIn(v, []any{"Pos"}, point(x, y))
		} else {
			v, err = setIn(v, []any{"Layer"}, json.Number(strconv.Itoa(*layer)))
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		if raw, err = marshalJSON(v); err != nil {
			return nil, err
		}
		comps[k] = prune(comp.Schema, raw)
	}
	return marshalJSON(struct {
		ID         string                     `json:"id"`
		Components map[string]json.RawMessage `json:"components"`
	}{id, comps})
}

// newObjectID is the id base of an object made from preset p: its name,
// else "object".
func newObjectID(p *god.Preset) string {
	if p == nil {
		return "object"
	}
	return p.Name
}

// newInstance builds the document JSON of an instance of the prefab key at
// (x, y): it overrides only what differs from the prefab, the Transform
// position and an explicit Layer.
func (t *tools) newInstance(key, id string, x, y float64, layer *int, chain []string) (json.RawMessage, error) {
	exp, err := t.expandPrefab(key, chain)
	if err != nil {
		return nil, err
	}
	patches := map[string]any{}
	if _, ok := exp.components[transformKey]; ok {
		patches[transformKey] = map[string]any{"Pos": point(x, y)}
	}
	if layer != nil {
		for _, k := range layerKeys {
			if _, ok := exp.components[k]; ok {
				patches[k] = map[string]any{"Layer": json.Number(strconv.Itoa(*layer))}
			}
		}
	}
	comps := map[string]json.RawMessage{}
	for _, k := range slices.Sorted(maps.Keys(patches)) {
		base, err := decodeJSON(exp.components[k])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		if diff, differs := diffPatch(base, patches[k]); differs {
			if comps[k], err = marshalJSON(diff); err != nil {
				return nil, err
			}
		}
	}
	return marshalJSON(struct {
		ID         string                     `json:"id"`
		Prefab     string                     `json:"runtime/prefab"`
		Components map[string]json.RawMessage `json:"components"`
	}{id, key, comps})
}

// diffPatch returns the part of patch that differs from base, and whether
// there is any.
func diffPatch(base, patch any) (any, bool) {
	pm, ok := patch.(map[string]any)
	bm, ok2 := base.(map[string]any)
	if !ok || !ok2 {
		return patch, !sameJSON(base, patch)
	}
	out := map[string]any{}
	for k, pv := range pm {
		if bv, has := bm[k]; has {
			if d, differs := diffPatch(bv, pv); differs {
				out[k] = d
			}
		} else {
			out[k] = pv
		}
	}
	return out, len(out) > 0
}

// sameJSON compares two decoded JSON values, numbers by value.
func sameJSON(a, b any) bool {
	an, aok := a.(json.Number)
	bn, bok := b.(json.Number)
	if aok && bok {
		x, err1 := an.Float64()
		y, err2 := bn.Float64()
		return err1 == nil && err2 == nil && x == y
	}
	ab, err1 := marshalJSON(a)
	bb, err2 := marshalJSON(b)
	return err1 == nil && err2 == nil && string(ab) == string(bb)
}

type placeArgs struct {
	Path   string   `json:"path"`
	Room   string   `json:"runtime/room"`
	Band   string   `json:"band"`
	Preset string   `json:"preset"`
	Prefab string   `json:"runtime/prefab"`
	X      *float64 `json:"x"`
	Y      *float64 `json:"y"`
	ID     string   `json:"id"`
	Layer  *int     `json:"layer"`
	Expect string   `json:"expect"`
}

func (t *tools) placeObject(_ context.Context, a placeArgs) (any, error) {
	if a.Preset != "" && a.Prefab != "" {
		return nil, errors.New(`give "preset" (such as demo.Crate) or "runtime/prefab" (a *.prefab.json key), not both`)
	}
	if a.X == nil || a.Y == nil {
		return nil, errors.New(`"x" and "y" are required`)
	}
	g, err := t.god()
	if err != nil {
		return nil, err
	}
	var p *god.Preset
	if a.Preset != "" {
		if p, err = g.preset(a.Preset); err != nil {
			return nil, err
		}
	}
	band, err := t.placeBand(a)
	if err != nil {
		return nil, err
	}
	var newID string
	out, err := t.editDocument(roomKey(a.Path, a.Room), a.Expect, func(text []byte, doc *document, info docInfo) ([]byte, error) {
		used := docIDs(doc)
		id := a.ID
		switch {
		case id != "" && used[id]:
			return nil, fmt.Errorf("id %q is already used in the document", id)
		case id == "" && a.Prefab != "":
			id = freshID(strings.TrimSuffix(path.Base(a.Prefab), ".prefab.json"), used)
		case id == "":
			id = freshID(newObjectID(p), used)
		}
		newID = id
		var obj json.RawMessage
		var err error
		if a.Prefab == "" {
			obj, err = t.newObject(g, p, id, *a.X, *a.Y, a.Layer)
		} else {
			if library.KindOf(a.Prefab) != library.KindPrefab {
				return nil, fmt.Errorf("prefab %q is not a *.prefab.json key", a.Prefab)
			}
			obj, err = t.newInstance(a.Prefab, id, *a.X, *a.Y, a.Layer, info.chain())
		}
		if err != nil {
			return nil, err
		}
		if band != "" {
			if obj, err = jsonedit.Set(obj, []byte(strconv.Quote(band)), "layer"); err != nil {
				return nil, err
			}
		}
		return jsonedit.Insert(text, obj, -1, "objects")
	})
	if err != nil {
		return nil, err
	}
	out["id"] = newID
	return out, nil
}

// placeBand is the world layer a placed object goes into: a.Band, else the
// world's editor.defaultLayer, else none; "" outside a world. A band the
// world does not have is an error, as is a band for a prefab.
func (t *tools) placeBand(a placeArgs) (string, error) {
	key := openDoc(a.Path)
	if !isWorldKey(key) {
		if a.Band != "" {
			return "", fmt.Errorf(`"band" is for the rooms of a world, and %s is not one`, a.Path)
		}
		return "", nil
	}
	_, data, err := t.readWorldFile(key)
	if err != nil {
		return "", err
	}
	f, err := worldfile.Decode(data)
	if err != nil {
		return "", fmt.Errorf("%s does not decode, so no edit is made: %w", a.Path, err)
	}
	band := a.Band
	if band == "" && len(f.Editor) > 0 {
		var ed struct {
			DefaultLayer string `json:"defaultLayer"`
		}
		if json.Unmarshal(f.Editor, &ed) == nil {
			band = ed.DefaultLayer
		}
	}
	if _, ok := f.LayerIndex(band); band != "" && !ok {
		return "", fmt.Errorf("%s has no layer %q", a.Path, band)
	}
	return band, nil
}

type removeObjectArgs struct{ objArgs }

func (t *tools) removeObject(_ context.Context, a removeObjectArgs) (any, error) {
	g, err := t.god()
	if err != nil {
		return nil, err
	}
	return t.editDocument(a.key(), a.Expect, func(text []byte, doc *document, info docInfo) ([]byte, error) {
		i, obj, err := locate(doc, a.objArgs)
		if err != nil {
			return nil, err
		}
		if obj.ID != "" {
			if refs := referencesTo(g, doc, i); len(refs) > 0 {
				return nil, fmt.Errorf("object %s is referenced by %s; change those references first", obj.label(i), strings.Join(refs, ", "))
			}
		}
		return jsonedit.Delete(text, "objects", i)
	})
}

// referencesTo lists where other objects of doc refer to the id of object i,
// as `object "x" component c $.Field`.
func referencesTo(g *godData, doc *document, i int) []string {
	id := doc.Objects[i].ID
	var refs []string
	for j, o := range doc.Objects {
		if j == i {
			continue
		}
		for _, k := range slices.Sorted(maps.Keys(o.Components)) {
			c := g.compByKey[k]
			if c == nil || c.Schema == nil {
				continue
			}
			v, err := decodeJSON(o.Components[k])
			if err != nil {
				continue
			}
			walkSchema(c.Schema, "$", v, func(p string, s *god.TypeSchema, v any) {
				if str, _ := v.(string); s.Format == god.FormatEntity && str == id {
					refs = append(refs, fmt.Sprintf("object %s component %s %s", o.label(j), k, p))
				}
			})
		}
	}
	return refs
}

func (t *tools) objectEditTools() []*mcp.Tool {
	return []*mcp.Tool{
		tool("place_object", "Place an object",
			"Adds an object at the end of the document's objects: a Transform at (x, y) with the components of a preset when one is "+
				"given (its features turned on, then its start values), or an instance of a prefab that overrides only the position. "+
				"The id is <preset or prefab name, else object>-<n> unless given. layer, when given, is written into the drawn components. "+
				"In a world (*.world.json) give room; x and y are then local to the room, "+
				"layer is the sublayer offset in the band (0 to 99), and the record's layer is band, else the world's editor.defaultLayer. Writes the document's file.",
			mcp.Object(map[string]*mcp.Schema{
				"path":   mcp.String("asset key of the document (a world or prefab)"),
				"runtime/room":   mcp.String("for a world: the id of the room to place the object in"),
				"band":   mcp.String("for a world: the layer id the object draws in; default editor.defaultLayer"),
				"preset": mcp.String("preset key, e.g. demo.Crate (list_presets); none for an object with only a Transform"),
				"runtime/prefab": mcp.String("asset key of a prefab to instantiate (list_assets kind prefab)"),
				"x":      mcp.Number("world x of the object"),
				"y":      mcp.Number("world y of the object"),
				"id":     mcp.String("id for the new object; default <name>-<n>"),
				"layer":  mcp.Integer("render layer for the drawn components", -32768, 32767),
				"expect": mcp.String("sha from read_document; the edit is refused if the file changed since"),
			}, "path", "x", "y"),
			editable, t.placeObject),
		tool("remove_object", "Remove an object",
			"Deletes an object from the document's file. Refused, naming the referrers, while another object refers to its id.",
			mcp.Object(objProps(nil), "path"),
			destructive, t.removeObject),
		tool("set_object_layer", "Set the layer of a world object",
			"Moves an object of a world room (*.world.json) to another of the world's draw layers by writing its record's layer. "+
				"Its drawn components keep their Layer, which is the sublayer offset in the band. Writes the document's file.",
			mcp.Object(objProps(map[string]*mcp.Schema{
				"layer": mcp.String("layer id of the world (read_document lists them)"),
			}), "path", "runtime/room", "layer"),
			editable, t.setObjectLayer),
	}
}

// prune leaves out of raw what equals the defaults, as files hold it; raw
// itself if it cannot.
func prune(s *god.TypeSchema, raw json.RawMessage) json.RawMessage {
	out, err := s.Prune(raw)
	if err != nil {
		return raw
	}
	return out
}
