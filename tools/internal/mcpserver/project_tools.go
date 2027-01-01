package mcpserver

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/tools/internal/layercheck"
	"github.com/weakpixel/engine/tools/internal/mcp"
	"github.com/weakpixel/engine/tools/internal/tilecheck"
	"github.com/weakpixel/engine/tools/internal/worldcheck"
)

// assetKinds are the values of list_assets' kind filter: the library's
// kinds, and "unknown" for files of no known kind.
var assetKinds = []string{
	string(library.KindTexture), string(library.KindAtlas), string(library.KindClipSet), string(library.KindTileset),
	string(library.KindMap), string(library.KindWorld), string(library.KindFont), string(library.KindShader),
	string(library.KindSound), string(library.KindMusic), string(library.KindBindings),
	string(library.KindPrefab), string(library.KindEffect), string(library.KindVoice), string(library.KindLanguage),
	string(library.KindDialogue), string(library.KindScript), "unknown",
}

// maxAssets bounds list_assets' limit.
const maxAssets = 5000

func (t *tools) projectTools() []*mcp.Tool {
	groupArg := mcp.String("only entries of this group (the part before ':', e.g. gfx)")
	return []*mcp.Tool{
		tool("project_info", "Project info",
			"Describes the project: its root, the asset root, where the GOD (component, feature and preset definitions) is read from, "+
				"the editor package and build tags, whether it is a script game (without Go code), whether a game runs and whether a tool is open, and warnings about missing settings. Changes nothing.",
			mcp.Object(nil), readOnly, t.projectInfo),
		tool("list_components", "List components",
			"Lists the component types of the GOD with key (Name or group.Name), Go type and the first line of their doc. Changes nothing.",
			mcp.Object(map[string]*mcp.Schema{"group": groupArg}), readOnly, t.listComponents),
		tool("describe_component", "Describe a component",
			"Returns one component type: its JSON schema (fields, types, enums, asset kinds, x-editor hints), the initial value an "+
				"editor writes for a new component, its doc and the features that add it. Changes nothing.",
			mcp.Object(map[string]*mcp.Schema{"key": mcp.String("component key, Name or group.Name (e.g. Transform)")}, "key"), readOnly, t.describeComponent),
		tool("list_presets", "List presets and features",
			"Lists the presets of the GOD (starting points for a new object: place_object and create_document take one) with key, "+
				"label, category, doc, features and the component keys an object made from it gets, and the features (named sets of "+
				"components an editor turns on and off) with key, label, category, the components they add and what they require. "+
				"An object is the set of components it holds; no component is required. Changes nothing.",
			mcp.Object(map[string]*mcp.Schema{"group": groupArg}), readOnly, t.listPresets),
		tool("list_assets", "List assets",
			"Lists the files of the asset library as asset keys (paths relative to the asset root) with their kind, sorted. Changes nothing.",
			mcp.Object(map[string]*mcp.Schema{
				"kind":   mcp.Enum("only assets of this kind", assetKinds...),
				"prefix": mcp.String("only keys starting with this (e.g. forest/)"),
				"limit":  mcp.Integer("at most this many keys (default 200)", 1, maxAssets),
			}), readOnly, t.listAssets),
		tool("check_assets", "Check assets",
			"Checks the asset library like `wpix assets check`: missing references, case mismatches, oversized textures and "+
				"other findings, each with the file. Changes nothing.",
			mcp.Object(nil), readOnly, t.checkAssets),
		tool("run_tests", "Run the game's tests",
			"Runs the tests of a script game like `wpix test`: the functions TestName(t) in its *_test.gs files. Returns how many passed, "+
				"failed and were skipped, and each failed test with its problems (file, line, message) and what it printed. Needs the engine release "+
				"that the project pins, which the first call downloads. With shots it also returns the first pictures that the tests take with "+
				"t.Shot(name), and the files of all: the way to see a state of the game that needs input first. Changes nothing in the project.",
			mcp.Object(map[string]*mcp.Schema{
				"run":   mcp.String("only tests whose name matches this regular expression (e.g. Hero)"),
				"shots": mcp.Boolean("take the pictures of t.Shot; needs a display (default false)"),
			}), readOnly, t.runTests),
		tool("list_documents", "List documents",
			"Lists the prefabs (*.prefab.json) and native worlds (*.world.json) of the asset library with their "+
				"name and object count (a world: its objects in all rooms, and its room count). Changes nothing.",
			mcp.Object(map[string]*mcp.Schema{"kind": mcp.Enum("only prefabs or worlds", "prefab", "world")}), readOnly, t.listDocuments),
	}
}

type noArgs struct{}

func (t *tools) projectInfo(context.Context, noArgs) (any, error) {
	p := t.p
	g := p.GOD()
	info := map[string]any{
		"root":         p.Root,
		"settingsFile": p.SettingsFile,
		"assetRoot":    p.AssetRoot,
		"godInputs":    nonNil(p.GODInputs),
		"scriptGame":   p.Script,
		"components":   len(g.components),
		"presets":      len(g.presets),
		"editor":       map[string]any{"game": p.Game, "tags": p.Tags},
		"gameRunning":  t.game.current() != nil,
		"toolRunning":  t.tool.current() != nil,
		"warnings":     nonNil(p.Warnings),
	}
	if g.err != nil {
		info["godError"] = g.err.Error()
	}
	if p.Settings != nil {
		ed := info["editor"].(map[string]any)
		ed["snap"] = cmp.Or(p.Settings.EditorSnap, "pixel")
		ed["grid"] = cmp.Or(p.Settings.EditorGrid, new(float64(16)))
		ed["prefabGrid"] = cmp.Or(p.Settings.EditorPrefabGrid, new(float64(16)))
	}
	return info, nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// god returns the merged GOD, or its load error.
func (t *tools) god() (*godData, error) {
	g := t.p.GOD()
	if g.err != nil {
		if t.p.Script {
			return nil, fmt.Errorf("the components of the script libraries could not be read: %v", g.err)
		}
		return nil, fmt.Errorf("the GOD files could not be read (run go generate in the game?): %v", g.err)
	}
	return g, nil
}

// firstLine is the first line of a doc comment.
func firstLine(doc string) string {
	line, _, _ := strings.Cut(doc, "\n")
	return line
}

type groupArgs struct {
	Group string `json:"group,omitempty"`
}

func (t *tools) listComponents(_ context.Context, a groupArgs) (any, error) {
	g, err := t.god()
	if err != nil {
		return nil, err
	}
	type entry struct {
		Key    string `json:"key"`
		GoType string `json:"goType,omitempty"`
		Doc    string `json:"doc,omitempty"`
	}
	out := []entry{}
	for _, c := range g.components {
		if a.Group == "" || c.Group == a.Group {
			out = append(out, entry{c.Key(), c.GoType, firstLine(c.Doc)})
		}
	}
	return map[string]any{"components": out}, nil
}

type keyArgs struct {
	Key string `json:"key"`
}

// unknownKey is the error for a key the GOD lacks, naming keys with the
// same name in other groups.
func unknownKey(what, key string, keys []string) error {
	_, name := god.SplitKey(key)
	var similar []string
	for _, k := range keys {
		if _, n := god.SplitKey(k); strings.EqualFold(n, name) {
			similar = append(similar, k)
		}
	}
	if len(similar) > 0 {
		return fmt.Errorf("unknown %s %q; did you mean %s?", what, key, strings.Join(similar, ", "))
	}
	return fmt.Errorf("unknown %s %q (keys are Name or group.Name; list them with list_%ss)", what, key, strings.ReplaceAll(what, " ", "_"))
}

func (t *tools) describeComponent(_ context.Context, a keyArgs) (any, error) {
	g, err := t.god()
	if err != nil {
		return nil, err
	}
	c := g.compByKey[a.Key]
	if c == nil {
		var keys []string
		for _, c := range g.components {
			keys = append(keys, c.Key())
		}
		return nil, unknownKey("component", a.Key, keys)
	}
	features := []string{}
	for _, f := range g.features {
		if slices.ContainsFunc(f.Components, func(fc god.FeatureComponent) bool { return fc.Component == a.Key }) {
			features = append(features, f.Key())
		}
	}
	out := map[string]any{"key": c.Key(), "goType": c.GoType, "doc": c.Doc, "schema": c.Schema, "features": features}
	if c.Schema != nil {
		out["initialValue"] = c.Schema.InitialValue()
	}
	return out, nil
}

// presetEntry is a preset in list_presets.
type presetEntry struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	Category   string   `json:"category,omitempty"`
	Doc        string   `json:"doc,omitempty"`
	Features   []string `json:"features"`
	Components []string `json:"components"`
	Error      string   `json:"error,omitempty"`
}

// featureEntry is a feature in list_presets.
type featureEntry struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	Category   string   `json:"category,omitempty"`
	Doc        string   `json:"doc,omitempty"`
	OneOf      string   `json:"oneOf,omitempty"`
	Requires   []string `json:"requires,omitempty"`
	Components []string `json:"components"`
}

func (t *tools) listPresets(_ context.Context, a groupArgs) (any, error) {
	g, err := t.god()
	if err != nil {
		return nil, err
	}
	presets := []presetEntry{}
	for _, p := range g.presets {
		if a.Group != "" && p.Group != a.Group {
			continue
		}
		e := presetEntry{Key: p.Key(), Label: p.Label, Category: p.Category, Doc: firstLine(p.Doc), Features: nonNil(p.Features), Components: []string{}}
		comps, err := presetComponents(g, &p)
		if err != nil {
			e.Error = err.Error()
		}
		e.Components = componentKeys(comps)
		presets = append(presets, e)
	}
	features := []featureEntry{}
	for _, f := range g.features {
		if a.Group != "" && f.Group != a.Group {
			continue
		}
		e := featureEntry{Key: f.Key(), Label: f.Label, Category: f.Category, Doc: firstLine(f.Doc), OneOf: f.OneOf, Requires: f.Requires, Components: []string{}}
		for _, c := range f.Components {
			e.Components = append(e.Components, c.Component)
		}
		features = append(features, e)
	}
	return map[string]any{"presets": presets, "features": features}, nil
}

// assetFile is one file of the asset library.
type assetFile struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
}

// assetFiles lists every file below the asset root, sorted by key.
// Folders and files starting with "." are skipped, and so are the files
// .assetignore files ignore: they are not part of the game.
func (t *tools) assetFiles() ([]assetFile, error) {
	root := t.p.AssetRoot
	if root == "" {
		return nil, errNoAssetRoot
	}
	ig, _ := library.ReadIgnore(os.DirFS(root), library.WithTests()) // bad lines: wpix assets check reports them
	var files []assetFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && p != root {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if ignored, _ := ig.Match(key, false); ignored {
			return nil
		}
		kind := string(library.KindOf(key))
		if kind == "" {
			kind = "unknown"
		}
		files = append(files, assetFile{key, kind})
		return nil
	})
	slices.SortFunc(files, func(a, b assetFile) int { return strings.Compare(a.Key, b.Key) })
	return files, err
}

type listAssetsArgs struct {
	Kind   string `json:"kind"`
	Prefix string `json:"prefix"`
	Limit  int    `json:"limit"`
}

func (t *tools) listAssets(_ context.Context, a listAssetsArgs) (any, error) {
	files, err := t.assetFiles()
	if err != nil {
		return nil, err
	}
	limit := a.Limit
	if limit == 0 {
		limit = 200
	}
	out := []assetFile{}
	total := 0
	for _, f := range files {
		if (a.Kind != "" && f.Kind != a.Kind) || !strings.HasPrefix(f.Key, a.Prefix) {
			continue
		}
		total++
		if len(out) < limit {
			out = append(out, f)
		}
	}
	return map[string]any{"assets": out, "total": total, "truncated": total > len(out)}, nil
}

func (t *tools) checkAssets(context.Context, noArgs) (any, error) {
	if t.p.AssetRoot == "" {
		return nil, errNoAssetRoot
	}
	_, findings, err := library.Scan(os.DirFS(t.p.AssetRoot))
	if err != nil {
		return nil, fmt.Errorf("the library cannot be read: %v", err)
	}
	layers, err := layercheck.Findings(t.p.AssetRoot)
	if err != nil {
		return nil, err
	}
	tiles, err := tilecheck.Findings(os.DirFS(t.p.AssetRoot))
	if err != nil {
		return nil, err
	}
	worlds, err := worldcheck.Findings(os.DirFS(t.p.AssetRoot))
	if err != nil {
		return nil, err
	}
	findings = slices.Concat(findings, layers, tiles, worlds)
	type finding struct {
		Severity string `json:"severity"`
		Path     string `json:"path"`
		Msg      string `json:"msg"`
	}
	out := []finding{}
	errs, warns := 0, 0
	for _, f := range findings {
		out = append(out, finding{f.Severity.String(), f.Path, f.Msg})
		if f.Severity == library.Error {
			errs++
		} else {
			warns++
		}
	}
	return map[string]any{"findings": out, "errors": errs, "warnings": warns}, nil
}

type listDocumentsArgs struct {
	Kind string `json:"kind"`
}

func (t *tools) listDocuments(_ context.Context, a listDocumentsArgs) (any, error) {
	files, err := t.assetFiles()
	if err != nil {
		return nil, err
	}
	type entry struct {
		Path    string `json:"path"`
		Kind    string `json:"kind"`
		Name    string `json:"name,omitempty"`
		Objects int    `json:"objects"`
		Rooms   int    `json:"rooms,omitempty"`
		Error   string `json:"error,omitempty"`
	}
	out := []entry{}
	for _, f := range files {
		if (f.Kind != "prefab" && f.Kind != "world") || (a.Kind != "" && f.Kind != a.Kind) {
			continue
		}
		e := entry{Path: f.Key, Kind: f.Kind}
		data, err := os.ReadFile(filepath.Join(t.p.AssetRoot, filepath.FromSlash(f.Key)))
		if err == nil && f.Kind == "world" {
			e.Name, e.Rooms, e.Objects, err = worldSummary(data)
		} else if err == nil {
			var doc *document
			doc, err = parseDocument(data)
			if doc != nil {
				e.Name, e.Objects = doc.Name, len(doc.Objects)
			}
		}
		if err != nil {
			e.Error = err.Error()
		}
		out = append(out, e)
	}
	return map[string]any{"documents": out}, nil
}

// errNotDocument is returned for a path that is no world or prefab.
var errNotDocument = errors.New("not a document: the path must end in .world.json or .prefab.json")
