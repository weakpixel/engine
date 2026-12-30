package bridge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/runtime/anim"
	"github.com/weakpixel/engine/runtime/god"
)

// formatAsset is the TypeSchema format of asset key fields.
const formatAsset = "asset"

// candidate is what a dropped asset can create: a new object with a
// Transform and the feature turned on, or (feature "") with component
// added, and the component and JSON path of the asset field the file goes
// into.
type candidate struct {
	feature   string
	component string
	field     []string
}

// key is the feature key, else the component key: the option the host
// chooses from.
func (c candidate) key() string {
	if c.feature != "" {
		return c.feature
	}
	return c.component
}

// candidates returns what a file of kind can create: the features whose
// own components have an asset field of kind, in Features order (sorted
// by key). A feature's required features don't count: a clip fits
// Animation, not Sprite. Only when no feature fits (a game's own component
// with an asset field, or a build without features) are the registered
// components with such a field the candidates.
func candidates(kind string) []candidate {
	if out := featureCandidates(kind); len(out) > 0 {
		return out
	}
	return componentCandidates(kind)
}

func featureCandidates(kind string) []candidate {
	var out []candidate
	for f := range god.Features() {
		for _, fc := range f.Components {
			c, ok := god.LookupComponent(god.SplitKey(fc.Component))
			if !ok {
				continue
			}
			if field, ok := assetField(c.Schema, kind); ok {
				out = append(out, candidate{feature: f.Key(), component: fc.Component, field: field})
				break
			}
		}
	}
	return out
}

// componentCandidates returns the registered components that are not
// internal and have an asset field of kind, in Components order (sorted by
// key).
func componentCandidates(kind string) []candidate {
	var out []candidate
	for c := range god.Components() {
		if c.Internal {
			continue
		}
		if field, ok := assetField(c.Schema, kind); ok {
			out = append(out, candidate{component: c.Key(), field: field})
		}
	}
	return out
}

// assetField finds the first property (depth first, sorted names, but a
// property named ID before the others) of s with format "asset" and x-asset
// kind, and returns its path. ID first because it is the main asset of a
// component (Sprite's image), and other fields of the same kind
// (Sprite.Aux, a shader's second image) sort before it.
func assetField(s *god.TypeSchema, kind string) ([]string, bool) {
	if s == nil {
		return nil, false
	}
	if s.Format == formatAsset && s.XAsset == kind {
		return []string{}, true
	}
	names := make([]string, 0, len(s.Properties))
	for n := range s.Properties {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int {
		switch {
		case a == b:
			return 0
		case a == "ID":
			return -1
		case b == "ID":
			return 1
		}
		return strings.Compare(a, b)
	})
	for _, n := range names {
		if p, ok := assetField(s.Properties[n], kind); ok {
			return append([]string{n}, p...), true
		}
	}
	return nil, false
}

// drop creates an object for a file dropped on the canvas: it finds the
// features (else components) that can hold the file, asks the host to choose when there
// are several, and sends "create" with the new object. A dropped prefab
// becomes an instance of it.
func (b *Bridge) drop(m inbound) {
	if b.Document() == nil {
		b.sendError(fmt.Errorf("drop %s: no document is open", m.Path))
		return
	}
	kind := kindOf(m.Path)
	at := b.WindowToWorld(image.Pt(int(math.Round(m.X)), int(math.Round(m.Y))))
	if kind == "prefab" {
		b.createInstance(m.Path, at)
		return
	}
	if kind == "" {
		b.sendError(fmt.Errorf("drop %s: no feature or component takes this kind of file", m.Path))
		return
	}
	cands := candidates(kind)
	if m.Option != "" {
		// The host's choice, or a component it names itself.
		cands = filterKey(append(cands, componentCandidates(kind)...), m.Option)
		if len(cands) > 1 {
			cands = cands[:1]
		}
	}
	switch len(cands) {
	case 0:
		b.sendError(fmt.Errorf("drop %s: no feature or component has a %s field", m.Path, kind))
		return
	case 1:
	default:
		opts := make([]string, len(cands))
		for i, c := range cands {
			opts[i] = c.key()
		}
		b.send(chooseMsg{Type: "choose", Path: m.Path, X: m.X, Y: m.Y, Options: opts})
		return
	}
	key, err := b.assetKey(kind, m.Path)
	if err != nil {
		b.sendError(fmt.Errorf("drop %s: %w", m.Path, err))
		return
	}
	obj, err := b.dropObject(cands[0], key, at)
	if err == nil {
		obj, err = b.attachToRoot(obj, b.SnapNew(at))
	}
	if err != nil {
		b.sendError(fmt.Errorf("drop %s: %w", m.Path, err))
		return
	}
	b.sendCreate("drop "+m.Path, obj)
}

func filterKey(cs []candidate, key string) []candidate {
	var out []candidate
	for _, c := range cs {
		if c.key() == key {
			out = append(out, c)
		}
	}
	return out
}

// defaultFontSize is the size, in pixels, of a font file dropped on a field:
// a font key needs one.
const defaultFontSize = "16"

// fileKind returns the kind of the asset file p, by its name or, for a plain
// *.json or *.xml, by its content.
func (b *Bridge) fileKind(p string) (fileformat.Kind, error) {
	fsys := b.Engine().FS()
	if fsys == nil {
		return fileformat.KindOf(p), nil
	}
	return fileformat.KindOfFile(fsys, p)
}

// assetKey is the key a dropped file goes into a field of the asset kind
// field with: the path itself, except for a file with several parts, of
// which a field holds one. An animation gives its default clip (or the first
// one), an atlas, export or tileset its first frame, and a font the
// size 16.
func (b *Bridge) assetKey(field, p string) (string, error) {
	switch field {
	case "clip":
		return b.clipKey(p)
	case "font":
		return p + "#" + defaultFontSize, nil
	case "sprite":
		kind, err := b.fileKind(p)
		if err != nil || kind == fileformat.KindTexture {
			return p, err
		}
		return b.frameKey(p)
	}
	return p, nil
}

func (b *Bridge) clipKey(p string) (string, error) {
	h, err := anim.LoadClipSetSync(b.Document().Scope(), p)
	if err != nil {
		return "", err
	}
	set := b.Engine().Stores().ClipSets().Get(h)
	name := set.Default
	if name == "" && len(set.Names) > 0 {
		name = set.Names[0]
	}
	if name == "" {
		return "", fmt.Errorf("no clips")
	}
	return p + "#" + name, nil
}

func (b *Bridge) frameKey(p string) (string, error) {
	h, err := render.LoadAtlasSync(b.Document().Scope(), p)
	if err != nil {
		return "", err
	}
	stores := b.Engine().Stores()
	frames := stores.Atlases().Get(h).Order
	if len(frames) == 0 {
		return "", fmt.Errorf("no frames")
	}
	return p + "#" + stores.Sprites().Key(frames[0]).Sub, nil
}

// dropObject builds the document JSON of the object a drop of key creates
// from c: a Transform, the components that turning c's feature on adds
// (with its requirements, as god.ToggleFeature gives them) or else c's
// component, and key in the asset field; see [Bridge.newObject] for the
// rest. Its id is "<feature or component name>-<n>".
func (b *Bridge) dropObject(c candidate, key string, pos gfx.Vec2) (json.RawMessage, error) {
	comps := map[string]json.RawMessage{editor.TransformKey: json.RawMessage(`{}`)}
	if c.feature != "" {
		ch, err := god.ToggleFeature(comps, c.feature, true)
		if err != nil {
			return nil, err
		}
		maps.Copy(comps, ch.Add)
	} else {
		comps[c.component] = json.RawMessage(`{}`)
	}
	// Filled, so the path of the asset field exists.
	raw, err := fill(c.component, comps[c.component])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.component, err)
	}
	if comps[c.component], err = setPath(raw, c.field, key); err != nil {
		return nil, fmt.Errorf("%s: %w", c.component, err)
	}
	name := c.key()
	_, name = god.SplitKey(name)
	return b.newObject(name, comps, pos)
}

// newObject builds the document JSON of a new object that holds comps
// (keyed by component key; it must hold a Transform): the Transform at pos
// and every value written as files hold it, without what
// equals the defaults. Its id is "<name>-<n>" (name lower-cased), unused in
// the document.
func (b *Bridge) newObject(name string, comps map[string]json.RawMessage, pos gfx.Vec2) (json.RawMessage, error) {
	pos = b.creationPos(pos, comps["ScreenSpace"] != nil)
	at, err := json.Marshal(pos)
	if err != nil {
		return nil, err
	}
	if comps[editor.TransformKey], err = setField(comps[editor.TransformKey], "Pos", at); err != nil {
		return nil, fmt.Errorf("%s: %w", editor.TransformKey, err)
	}
	for key, raw := range comps {
		s := componentSchema(key)
		if s == nil {
			continue
		}
		if comps[key], err = s.Prune(raw); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return json.Marshal(struct {
		ID         string                     `json:"id"`
		Components map[string]json.RawMessage `json:"components"`
	}{b.freshID(name), comps})
}

// fill is raw with the defaults of the component key filled in.
func fill(key string, raw json.RawMessage) (json.RawMessage, error) {
	if s := componentSchema(key); s != nil {
		return s.Fill(raw)
	}
	return raw, nil
}

// componentSchema is the type schema of the component key, registered or
// data only, else nil.
func componentSchema(key string) *god.TypeSchema {
	if c, ok := god.LookupComponent(god.SplitKey(key)); ok {
		return c.Schema
	}
	if c, ok := god.DataOnlyComponent(key); ok {
		return c.Schema
	}
	return nil
}

// setField sets the top-level field name of the JSON object raw (empty
// for {}) to value.
func setField(raw json.RawMessage, name string, value json.RawMessage) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber() // keep numbers exactly as encoded
		if err := dec.Decode(&obj); err != nil {
			return nil, err
		}
	}
	obj[name] = value
	return json.Marshal(obj)
}

// freshID returns "<name>-<n>" (name lower-cased) with the smallest n >= 1
// that no object of the document uses.
func (b *Bridge) freshID(name string) string {
	used := map[string]bool{}
	for _, id := range b.IDs() {
		used[id] = true
	}
	base := strings.ToLower(name)
	for n := 1; ; n++ {
		if id := fmt.Sprintf("%s-%d", base, n); !used[id] {
			return id
		}
	}
}

// setPath sets the string at path in the JSON object raw.
func setPath(raw json.RawMessage, path []string, value string) (json.RawMessage, error) {
	if len(path) == 0 {
		return json.Marshal(value)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // keep numbers exactly as encoded
	var obj map[string]json.RawMessage
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	inner, err := setPath(obj[path[0]], path[1:], value)
	if err != nil {
		return nil, err
	}
	obj[path[0]] = inner
	return json.Marshal(obj)
}

// creationPos converts the viewport's world point to the root's stored position.
func (b *Bridge) creationPos(at gfx.Vec2, screen bool) gfx.Vec2 {
	if !screen || b.OpenRoom() == "" {
		return b.DocumentPos(b.SnapNew(at))
	}
	size := ecs.GetResource[extract.Screen](b.Engine().World()).Size
	pos := b.Engine().Camera().WorldToScreen(at, size)
	if b.Snap() == editor.SnapGrid {
		grid := b.ActiveGrid()
		grid.Origin = b.DocumentPos(grid.Origin)
		pos = grid.Snap(pos, gfx.Vec2{X: 1, Y: 1})
	}
	return pos
}
