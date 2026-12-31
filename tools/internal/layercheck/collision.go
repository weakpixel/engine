package layercheck

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/asset/library"
)

// colliderKey is the component key of collision.Collider.
const colliderKey = "Collider"

// scriptCategory finds the categories that a script names in the text.
var scriptCategory = regexp.MustCompile("collision\\.Category\\(\\s*[\"`]([^\"`]+)[\"`]\\s*\\)")

// categoryUse collects which collision categories a game's files use.
type categoryUse struct {
	// used are the names that a collider, a tile layer or a tile has, or
	// that a script says.
	used map[string]bool
	// reacts maps each name some collider reacts to to the first file that
	// says so.
	reacts map[string]string

	findings []library.Finding
}

func newCategoryUse() *categoryUse {
	return &categoryUse{used: map[string]bool{"default": true}, reacts: map[string]string{}}
}

// add reads the file key: a prefab, a world, a tileset or a script.
func (u *categoryUse) add(key string, data []byte) {
	if strings.HasSuffix(key, ".gs") {
		u.addScript(data)
		return
	}
	switch library.KindOf(key) {
	case library.KindWorld:
		u.addWorld(key, data)
	case library.KindPrefab:
	case library.KindTileset:
		u.addTileset(key, data)
		return
	default:
		return
	}
	var doc any
	if json.Unmarshal(data, &doc) == nil { // else the library check reports it
		u.colliders(key, doc)
	}
}

func (u *categoryUse) addScript(text []byte) {
	for _, m := range scriptCategory.FindAllSubmatch(text, -1) {
		u.used[string(m[1])] = true
	}
}

func (u *categoryUse) addWorld(key string, data []byte) {
	f, err := worldfile.Decode(data)
	if err != nil {
		return // the library check reports it
	}
	if err := worldfile.CheckCollision(data); err != nil {
		for line := range strings.SplitSeq(err.Error(), "\n") {
			u.error(key, line)
		}
	}
	for _, l := range f.Layers {
		u.used[l.CollisionCategory] = true
	}
}

// addTileset reads the categories that tiles have themselves.
func (u *categoryUse) addTileset(key string, data []byte) {
	ts, err := tiled.DecodeTileset(data)
	if err != nil {
		return // the library check reports it
	}
	for _, t := range ts.Tiles {
		name, err := t.Props.CollisionCategory()
		if err != nil {
			u.error(key, fmt.Sprintf("tile %d: %v", t.ID, err))
		} else if name != "" {
			u.used[name] = true
		}
	}
}

// colliders finds the colliders anywhere in v: those of objects, of prefab
// instances and of the parts in them.
func (u *categoryUse) colliders(key string, v any) {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			u.colliders(key, e)
		}
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			if c, ok := v[name].(map[string]any); ok && name == colliderKey {
				u.collider(key, c)
				continue
			}
			u.colliders(key, v[name])
		}
	}
}

// collider reads one collider. The old fields are errors: with them no
// object of the file spawns.
func (u *categoryUse) collider(key string, c map[string]any) {
	for _, f := range [][2]string{{"Layer", "Category"}, {"Mask", "ReactsTo"}} { // in this order, for the report
		if _, ok := c[f[0]]; ok {
			u.error(key, fmt.Sprintf("Collider.%s is a list of names in %s now", f[0], f[1]))
		}
	}
	for _, name := range u.names(key, "Category", c) {
		u.used[name] = true
	}
	for _, name := range u.names(key, "ReactsTo", c) {
		if _, ok := u.reacts[name]; !ok {
			u.reacts[name] = key
		}
	}
}

// names returns the names in the field of the collider c.
func (u *categoryUse) names(key, field string, c map[string]any) []string {
	v, ok := c[field]
	if !ok {
		return nil
	}
	list, ok := v.([]any)
	var names []string
	for _, e := range list {
		name, isName := e.(string)
		ok = ok && isName && name != ""
		names = append(names, name)
	}
	if !ok {
		u.error(key, fmt.Sprintf(`Collider.%s: want a list of category names, such as ["player"]`, field))
		return nil
	}
	return names
}

func (u *categoryUse) error(key, msg string) {
	u.findings = append(u.findings, library.Finding{Severity: library.Error, Path: key, Msg: msg})
}

// unmatched returns a warning for each name that a collider reacts to and
// nothing is: often a typing mistake. Code can give an object a category
// too, so it is no error.
func (u *categoryUse) unmatched() []library.Finding {
	var out []library.Finding
	for _, name := range slices.Sorted(maps.Keys(u.reacts)) {
		if !u.used[name] {
			out = append(out, library.Finding{Severity: library.Warning, Path: u.reacts[name],
				Msg: fmt.Sprintf("Collider.ReactsTo: no collider, tile layer, tile or script uses the collision category %q", name)})
		}
	}
	return out
}

// readCategories reads every file under fsys that can name a category.
func readCategories(fsys fs.FS) (*categoryUse, error) {
	u := newCategoryUse()
	err := fs.WalkDir(fsys, ".", func(key string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if kind := library.KindOf(key); !strings.HasSuffix(key, ".gs") && kind != library.KindWorld && kind != library.KindPrefab && kind != library.KindTileset {
			return nil
		}
		data, err := fs.ReadFile(fsys, key)
		if err != nil {
			return err
		}
		u.add(key, data)
		return nil
	})
	return u, err
}
