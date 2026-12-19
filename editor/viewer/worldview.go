package viewer

import (
	"encoding/json"
	"fmt"
	"image/color"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/editor/viewkit"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/tilemap"
)

// colMapRect outlines the maps of a world.
var colMapRect = color.RGBA{R: 60, G: 140, B: 220, A: 255}

// worldMap is one map of the world as the previewer lists it.
type worldMap struct {
	key    string
	rect   gfx.Rect // in world pixels
	levels []string
	handle tilemap.MapHandle
}

// worldView shows a Tiled world: all its maps at their world positions, each
// outlined and labelled with its file and the levels that use it.
type worldView struct {
	tiledBase
	handle   tilemap.TiledWorldHandle
	versions []uint32 // the world's, then each map's, to notice a reload
	ents     []ecs.Entity
	maps     []worldMap
	// hover and sel index maps, -1 for none.
	hover, sel int
}

// Open implements [toolshell.Tool].
func (v *worldView) Open(s *toolshell.Shell, key string) error {
	v.shell, v.key = s, key
	v.hover, v.sel = -1, -1
	h, err := tilemap.LoadTiledWorldSync(v.scope, key)
	if err != nil {
		return fmt.Errorf("view: %w", err)
	}
	v.handle = h
	if err := v.spawn(); err != nil {
		return err
	}
	v.ready = true
	s.Frame(v.bounds())
	return nil
}

// spawn creates the layer entities of every map and lists the maps.
func (v *worldView) spawn() error {
	e := v.shell.Engine()
	ents, err := tilemap.SpawnTiledWorld(e.World(), e.Stores().TiledWorlds(), e.Stores().Maps(), v.handle, tilemap.SpawnOptions{})
	if err != nil {
		return fmt.Errorf("view: %w", err)
	}
	v.ents = ents
	look := lookupOf(v.shell)
	v.maps = v.maps[:0]
	for _, wm := range e.Stores().TiledWorlds().Get(v.handle).Maps {
		key := e.Stores().Maps().Key(wm.Map).Path
		b := e.Stores().Maps().Get(wm.Map).Bounds()
		v.maps = append(v.maps, worldMap{
			key: key, handle: wm.Map, levels: levelsOfMap(look, key),
			rect: gfx.Rect{Min: b.Min.Add(wm.Pos), Max: b.Max.Add(wm.Pos)},
		})
	}
	v.versions = v.currentVersions()
	return nil
}

// currentVersions are the store versions of the world and of its maps.
func (v *worldView) currentVersions() []uint32 {
	st := v.shell.Engine().Stores()
	out := []uint32{st.TiledWorlds().Generic().Version(asset.HandleOf[tilemap.TiledWorld](v.handle.Ref))}
	for _, m := range st.TiledWorlds().Get(v.handle).Maps {
		out = append(out, st.Maps().Generic().Version(asset.HandleOf[tilemap.Map](m.Map.Ref)))
	}
	return out
}

// bounds is the union of the map rectangles.
func (v *worldView) bounds() gfx.Rect {
	if len(v.maps) == 0 {
		return gfx.Rect{}
	}
	r := v.maps[0].rect
	for _, m := range v.maps[1:] {
		r.Min = gfx.Vec2{X: min(r.Min.X, m.rect.Min.X), Y: min(r.Min.Y, m.rect.Min.Y)}
		r.Max = gfx.Vec2{X: max(r.Max.X, m.rect.Max.X), Y: max(r.Max.Y, m.rect.Max.Y)}
	}
	return r
}

// close removes the layer entities.
func (v *worldView) close(s *toolshell.Shell) {
	w := s.Engine().World()
	for _, en := range v.ents {
		if w.IsAlive(en) {
			w.DeleteEntity(en)
		}
	}
	v.ents, v.ready = nil, false
}

// mapAt returns the index of the smallest map rectangle holding p, or -1.
func (v *worldView) mapAt(p gfx.Vec2) int {
	best, bestArea := -1, float32(0)
	for i, m := range v.maps {
		if !m.rect.Contains(p) {
			continue
		}
		area := (m.rect.Max.X - m.rect.Min.X) * (m.rect.Max.Y - m.rect.Min.Y)
		if best < 0 || area < bestArea {
			best, bestArea = i, area
		}
	}
	return best
}

// Update implements [toolshell.Tool]: a reloaded world or map, the map under
// the mouse, a click that selects it and a double click that opens its first
// level.
func (v *worldView) Update(s *toolshell.Shell) {
	if !v.ready {
		return
	}
	if !slices.Equal(v.currentVersions(), v.versions) {
		v.close(s)
		if err := v.spawn(); err != nil {
			s.ReportError(err)
			return
		}
		v.ready = true
		s.SetContent(v.bounds())
		v.hover = -1
		v.sel = min(v.sel, len(v.maps)-1)
	}
	v.hover = v.mapAt(s.MouseWorld())
	click, double := v.ptr.update(s)
	switch {
	case double:
		if v.hover >= 0 && len(v.maps[v.hover].levels) > 0 {
			s.OpenFile(v.maps[v.hover].levels[0])
		}
	case click:
		if v.hover == v.sel {
			v.sel = -1
		} else {
			v.sel = v.hover
		}
	}
}

// mapLabel is what is written on a map: its file and its levels.
func (m *worldMap) label() string {
	text := path.Base(m.key)
	if len(m.levels) > 0 {
		names := make([]string, len(m.levels))
		for i, l := range m.levels {
			names[i] = path.Base(l)
		}
		text += " → " + strings.Join(names, ", ")
	}
	return text
}

// Draw implements [toolshell.Tool]: each map's rectangle with its label.
func (v *worldView) Draw(s *toolshell.Shell, screen ebiten.FinalScreen) {
	if !v.ready {
		return
	}
	rect := func(r gfx.Rect, c color.RGBA, width float32) {
		w := s.WindowRect(r)
		s.StrokePolyline(screen, []gfx.Vec2{w.Min, {X: w.Max.X, Y: w.Min.Y}, w.Max, {X: w.Min.X, Y: w.Max.Y}}, true, width, c)
	}
	for i := range v.maps {
		m := &v.maps[i]
		rect(m.rect, colMapRect, 1)
		w := s.WindowRect(m.rect)
		if text := m.label(); v.cache.Fits(text, w.Max.X-w.Min.X) {
			v.cache.Draw(screen, text, w.Min.X+2, w.Min.Y+2)
		}
	}
	for _, i := range []int{v.hover, v.sel} {
		if i < 0 || i >= len(v.maps) {
			continue
		}
		c := colHoverLine
		if i == v.sel {
			c = colSelLine
		}
		rect(v.maps[i].rect, c, 2)
		w := s.WindowRect(v.maps[i].rect)
		v.cache.Draw(screen, v.maps[i].label(), w.Min.X+2, w.Min.Y+2)
	}
}

// State implements [toolshell.Tool].
func (v *worldView) State() toolshell.State {
	p := toolshell.State{Title: path.Base(v.key)}
	if !v.ready {
		return p
	}
	b := v.bounds()
	world := []toolshell.Control{
		toolshell.Readout("world.maps", "Maps", strconv.Itoa(len(v.maps))),
		toolshell.Readout("world.bounds", "Bounds", viewkit.RectText(b)),
	}
	p.Groups = []toolshell.Group{v.mapsSection(), {ID: "world", Label: "World", Controls: world}, v.mapSection(), v.shell.ViewGroup()}
	return p
}

// mapsSection is the group with the maps as a selection-only collection:
// an item's ID is from mapIDs, its label the file's base name, and "" selects
// none.
func (v *worldView) mapsSection() toolshell.Group {
	ids := v.mapIDs()
	items := make([]toolshell.Item, len(v.maps))
	for i, m := range v.maps {
		items[i] = toolshell.Item{ID: ids[i], Label: path.Base(m.key)}
	}
	sel := ""
	if v.sel >= 0 && v.sel < len(v.maps) {
		sel = ids[v.sel]
	}
	return toolshell.Group{ID: "maps", Label: "Maps", Controls: []toolshell.Control{
		toolshell.Collection(idWorldMap, "Map", sel, items),
	}}
}

// mapIDs are the item IDs of the maps: the map's asset key, or "#<index>"
// for a map an earlier entry of the world already places.
func (v *worldView) mapIDs() []string {
	ids := make([]string, len(v.maps))
	seen := map[string]bool{}
	for i, m := range v.maps {
		ids[i] = m.key
		if seen[m.key] {
			ids[i] = "#" + strconv.Itoa(i)
		}
		seen[m.key] = true
	}
	return ids
}

// idWorldMap is the collection of the world's maps.
const idWorldMap = "world.map"

// CapWorldMaps is the world preview's capability: its control
// [idWorldMap] is documented in doc/design/tool-protocol.md#capabilities.
const CapWorldMaps = "world.maps"

// Capabilities implements [toolshell.Capable].
func (*worldView) Capabilities() []string { return []string{CapWorldMaps} }

// mapSection describes the selected map, else the one under the mouse.
func (v *worldView) mapSection() toolshell.Group {
	i, which := v.sel, "selected"
	if i < 0 {
		i, which = v.hover, "hover"
	}
	if i < 0 || i >= len(v.maps) {
		return toolshell.Group{ID: "map", Label: "Map", Controls: []toolshell.Control{
			toolshell.Readout("map.which", "Map", "click a map to select it, double click to open its level"),
		}}
	}
	m := &v.maps[i]
	fields := []toolshell.Control{
		toolshell.Readout("map.which", "Map", fmt.Sprintf("%d (%s)", i, which)),
		toolshell.Readout("map.file", "File", m.key),
		toolshell.Readout("map.pos", "Position", viewkit.PointText(m.rect.Min)),
		toolshell.Readout("map.size", "Size", fmt.Sprintf("%g × %g px", m.rect.Max.X-m.rect.Min.X, m.rect.Max.Y-m.rect.Min.Y)),
	}
	if len(m.levels) == 0 {
		fields = append(fields, toolshell.Readout("levels.none", "Levels", "none"))
	}
	for j, l := range m.levels {
		fields = append(fields, toolshell.Action("level."+strconv.Itoa(j), "Open "+path.Base(l)).WithHint(l))
	}
	fields = append(fields, toolshell.Action("map.preview", "Preview map").WithHint(m.key))
	return toolshell.Group{ID: "map", Label: "Map", Controls: fields}
}

// shownMap is the map the panel describes, or nil.
func (v *worldView) shownMap() *worldMap {
	for _, i := range []int{v.sel, v.hover} {
		if i >= 0 && i < len(v.maps) {
			return &v.maps[i]
		}
	}
	return nil
}

// Set implements [toolshell.Tool]: the map collection. It selects like a
// click on the map, but choosing the selected map again does not clear it,
// and it does not open a level.
func (v *worldView) Set(id string, val json.RawMessage) error {
	if id != idWorldMap {
		return fmt.Errorf("view: unknown control %q", id)
	}
	var item string
	if err := json.Unmarshal(val, &item); err != nil {
		return fmt.Errorf("view: bad map %s", val)
	}
	if item == "" {
		v.sel = -1
		return nil
	}
	i := slices.Index(v.mapIDs(), item)
	if i < 0 {
		return fmt.Errorf("view: no map %q in the world", item)
	}
	v.sel = i
	return nil
}

// Invoke implements [toolshell.Tool]: the actions of the shown map,
// "map.preview" and "level.<i>".
func (v *worldView) Invoke(command string, _ json.RawMessage) (json.RawMessage, error) {
	m := v.shownMap()
	if m == nil {
		return nil, fmt.Errorf("view: %w", toolshell.ErrUnknownCommand)
	}
	if command == "map.preview" {
		return nil, v.shell.OpenFile(m.key)
	}
	if j, ok := levelIndex(command, len(m.levels)); ok {
		return nil, v.shell.OpenFile(m.levels[j])
	}
	return nil, fmt.Errorf("view: %w", toolshell.ErrUnknownCommand)
}
