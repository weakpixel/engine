package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/weakpixel/engine/anim/animfile"
	"github.com/weakpixel/engine/fileformat"
	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/particles/fxfile"
	"github.com/weakpixel/engine/sheetfile"
	"github.com/weakpixel/engine/tools/internal/mcp"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// maxAssetText bounds the text write_asset_document accepts.
const maxAssetText = 4 << 20

// schemaAt returns the schema of the field at path below s.
func schemaAt(s *god.TypeSchema, path []any) (*god.TypeSchema, error) {
	for i, step := range path {
		if s == nil {
			return nil, fmt.Errorf("no field %s", describePath(path[:i+1]))
		}
		switch v := step.(type) {
		case string:
			next := s.Properties[v]
			if next == nil {
				next = s.AdditionalProperties
			}
			s = next
		case int:
			s = s.Items
		}
	}
	if s == nil {
		return nil, fmt.Errorf("no field %s", describePath(path))
	}
	return s, nil
}

type setAssetFieldArgs struct {
	objArgs
	Component string `json:"component"`
	Field     []any  `json:"field"`
	Asset     string `json:"asset"`
}

func (t *tools) setAssetField(_ context.Context, a setAssetFieldArgs) (any, error) {
	g, err := t.god()
	if err != nil {
		return nil, err
	}
	c := g.compByKey[a.Component]
	if c == nil {
		return nil, fmt.Errorf("unknown component %q", a.Component)
	}
	field, err := fieldPath(a.Field)
	if err != nil {
		return nil, err
	}
	if len(field) == 0 {
		return nil, errors.New(`"field" is required`)
	}
	fs, err := schemaAt(c.Schema, field)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", a.Component, err)
	}
	if fs.Format != "asset" {
		return nil, fmt.Errorf("%s.%s is not an asset field (describe_component marks them format asset)", a.Component, describePath(field))
	}
	if a.Asset != "" {
		if msg := t.checkAssetKey(fs.XAsset, a.Asset); msg != "" {
			return nil, fmt.Errorf("%s.%s: %s", a.Component, describePath(field), msg)
		}
	}
	value, _ := json.Marshal(a.Asset)
	return t.editDocument(a.key(), a.Expect, func(text []byte, doc *document, info docInfo) ([]byte, error) {
		i, obj, err := locate(doc, a.objArgs)
		if err != nil {
			return nil, err
		}
		out, err := t.setAt(text, info, i, obj, a.Component, field, value)
		if err != nil {
			return nil, fmt.Errorf("object %s: %w", obj.label(i), err)
		}
		return out, nil
	})
}

type createDocumentArgs struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Preset string `json:"preset"`
}

func (t *tools) createDocument(_ context.Context, a createDocumentArgs) (any, error) {
	t.docMu.Lock()
	defer t.docMu.Unlock()
	abs, key, err := t.p.AssetPath(a.Path)
	if err != nil {
		return nil, err
	}
	kind, err := documentKind(key)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(abs); err == nil {
		return nil, fmt.Errorf("%s already exists (create_document never overwrites; edit it with the edit tools)", key)
	}
	if kind == "world" && a.Preset != "" {
		return nil, errors.New(`"preset" is for prefabs; place_object adds objects to a room`)
	}
	data, err := t.newDocument(kind, key, a)
	if err != nil {
		return nil, err
	}
	if problems := t.problemsOf(key, data); len(problems) > 0 {
		return nil, fmt.Errorf("the new document would have problems, so nothing was written:\n- %s", strings.Join(problems, "\n- "))
	}
	if err := t.writeDocument(abs, key, nil, data); err != nil {
		return nil, err
	}
	return map[string]any{"path": key, "kind": kind, "sha": sha(data), "text": string(data)}, nil
}

// newTileSize is the tile size of a new world, in pixels.
var newTileSize = worldfile.Point{X: 16, Y: 16}

// newDocument is the text of a new document of kind at key.
func (t *tools) newDocument(kind, key string, a createDocumentArgs) ([]byte, error) {
	if kind == "world" {
		return worldfile.New(a.Name, newTileSize), nil
	}
	// A prefab holds exactly one object, so it starts with one.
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
	obj, err := t.newObject(g, p, strings.ToLower(newObjectID(p)), 0, 0, nil)
	if err != nil {
		return nil, err
	}
	name := a.Name
	if name == "" {
		name = strings.TrimSuffix(path.Base(key), ".prefab.json")
	}
	data, err := json.MarshalIndent(struct {
		Name    string            `json:"name"`
		Objects []json.RawMessage `json:"objects"`
	}{name, []json.RawMessage{obj}}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

type writeAssetArgs struct {
	Path   string `json:"path"`
	Text   string `json:"text"`
	Expect string `json:"expect"`
}

// writableKinds names what write_asset_document accepts.
const writableKinds = "*.prefab.json, *.world.json, *.sheet.json, *.anim.json and *.fx.json"

// checkAssetText decodes and validates text as the asset file key, by its
// suffix; it returns what is wrong, one problem per line.
func (t *tools) checkAssetText(key string, text []byte) error {
	switch fileformat.KindOf(key) {
	case fileformat.KindPrefab:
		if _, problems := t.checkDocument(key, text); len(problems) > 0 {
			return errors.New(strings.Join(problems, "\n"))
		}
		return nil
	case fileformat.KindWorld:
		if problems := t.checkWorld(key, text); len(problems) > 0 {
			return errors.New(strings.Join(problems, "\n"))
		}
		return nil
	case fileformat.KindSheet:
		_, err := sheetfile.Decode(text)
		return err
	case fileformat.KindAnim:
		def, err := animfile.Decode(text)
		if err != nil {
			return err
		}
		sheetAbs, sheetKey, err := t.p.AssetPath(path.Join(path.Dir(key), def.Sheet))
		if err != nil {
			return fmt.Errorf("sheet %q: %v", def.Sheet, err)
		}
		data, err := os.ReadFile(sheetAbs)
		if err != nil {
			return fmt.Errorf("sheet %q (%s) cannot be read: %v", def.Sheet, sheetKey, err)
		}
		sheet, err := animfile.DecodeSheet(data)
		if err != nil {
			return fmt.Errorf("sheet %s: %v", sheetKey, err)
		}
		var errs []string
		if _, findings := animfile.Diagnose(def, sheet); findings != nil {
			for _, f := range findings {
				if f.Level == animfile.LevelError {
					errs = append(errs, f.Msg)
				}
			}
		}
		if len(errs) > 0 {
			return errors.New(strings.Join(errs, "\n"))
		}
		return nil
	case fileformat.KindEffect:
		return t.checkEffectText(text)
	}
	return fmt.Errorf("%s cannot be written by this tool: it writes %s", key, writableKinds)
}

// checkEffectText decodes a particle effect with the engine's decoder and
// checks that every emitter's sprite and shader key names a file of that
// kind in the asset root, so a typo is refused before the write instead of
// drawing the placeholder in the game.
func (t *tools) checkEffectText(text []byte) error {
	spec, err := fxfile.Decode(text)
	if err != nil {
		return err
	}
	var errs []string
	for i, em := range spec.Emitters {
		for _, ref := range []struct{ field, kind, key string }{{"sprite", "sprite", em.Sprite}, {"shader", "shader", em.Shader}} {
			if ref.key == "" {
				continue
			}
			if msg := t.checkAssetKey(ref.kind, ref.key); msg != "" {
				errs = append(errs, fmt.Sprintf("emitters[%d].%s: %s", i, ref.field, msg))
			}
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	return nil
}

func (t *tools) writeAssetDocument(_ context.Context, a writeAssetArgs) (any, error) {
	t.docMu.Lock()
	defer t.docMu.Unlock()
	abs, key, err := t.p.AssetPath(a.Path)
	if err != nil {
		return nil, err
	}
	if len(a.Text) > maxAssetText || !utf8.ValidString(a.Text) {
		return nil, fmt.Errorf("text must be UTF-8 and at most %d bytes", maxAssetText)
	}
	text := []byte(a.Text)
	if err := t.checkAssetText(key, text); err != nil {
		return nil, fmt.Errorf("%s is not valid, so nothing was written:\n%v", key, err)
	}
	old, err := os.ReadFile(abs)
	created := errors.Is(err, os.ErrNotExist)
	if err != nil && !created {
		return nil, err
	}
	if !created {
		if err := checkExpect(key, a.Expect, old); err != nil {
			return nil, err
		}
	} else if a.Expect != "" {
		return nil, fmt.Errorf("%s does not exist, but expect was given", key)
	}
	out := map[string]any{"path": key, "created": created, "changed": created || string(old) != a.Text, "sha": sha(text)}
	if out["changed"] == true {
		var prev []byte
		if !created {
			prev = old
		}
		if err := t.writeDocument(abs, key, prev, text); err != nil {
			return nil, err
		}
		if !created {
			out["diff"] = lineDiff(old, text)
		}
	}
	return out, nil
}

func (t *tools) assetEditTools() []*mcp.Tool {
	return []*mcp.Tool{
		tool("set_asset_field", "Set an asset field",
			"Sets an asset field of a component (a sprite, clip, sound, font, shader, effect or prefab key). The key must exist in the "+
				"asset root and be a file of the kind the field takes (describe_component shows the field's x-asset). Changes only that "+
				"value in the document's file; on a prefab instance it is an override.",
			mcp.Object(objProps(map[string]*mcp.Schema{
				"component": componentArg, "field": fieldArg,
				"asset": mcp.String("asset key, e.g. chars/hero.aseprite.json#run; \"\" clears the field"),
			}), "path", "component", "field", "asset"),
			editable, t.setAssetField),
		tool("create_document", "Create a world or prefab",
			"Creates a new, valid *.world.json (tiles of 16 pixels, one objects layer \"main\" and one empty room \"start\") or *.prefab.json (one object: a Transform, plus the components of the given preset) under the asset root. "+
				"Refuses an existing file; missing folders are created.",
			mcp.Object(map[string]*mcp.Schema{
				"path":   mcp.String("asset key of the new file, ending in .world.json or .prefab.json"),
				"name":   mcp.String("the document's name (worlds: optional; prefabs: default the file name)"),
				"preset": mcp.String("prefabs only: the preset the prefab's object starts from, e.g. demo.Crate (list_presets)"),
			}, "path"),
			editable, t.createDocument),
		tool("write_asset_document", "Write an asset document",
			"Replaces the full text of a "+writableKinds+" file under the asset root (creating it if missing) after decoding and "+
				"validating it with the engine's own rules; invalid text is refused and nothing is written. expect is the sha of the "+
				"text you read; the write is refused if the file changed since. No other file kinds and no binary files.",
			mcp.Object(map[string]*mcp.Schema{
				"path":   mcp.String("asset key of the file"),
				"text":   mcp.String("the complete new text"),
				"expect": mcp.String("sha of the text you based this on (read_document returns it); omit for a new file"),
			}, "path", "text"),
			destructive, t.writeAssetDocument),
	}
}
