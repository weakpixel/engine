package editor

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/god"
)

// markerIcon is the icon the editor draws at an object that has a Transform
// and nothing drawn (a sound, a spawn point, a sensor), so it can be found
// and picked.
type markerIcon struct {
	// component is the key of the component that selects the icon.
	component string
	// glyph is the icon's pixels, one string per row, '#' set; every row
	// has the width of the first.
	glyph []string
	color color.RGBA
}

// markerIcons are tried in order: the first whose component the object
// holds wins, so the more telling components come first. Keys, not Go
// types, so the editor need not import the packages that declare them;
// a key the build does not register never matches.
var markerIcons = []markerIcon{
	{component: "SpawnPoint", color: color.RGBA{R: 120, G: 220, B: 120, A: 255}, glyph: []string{
		"..#.......",
		"..######..",
		"..#######.",
		"..######..",
		"..#.......",
		"..#.......",
		"..#.......",
		"..#.......",
		".###......",
	}},
	{component: "RoomExit", color: color.RGBA{R: 240, G: 170, B: 70, A: 255}, glyph: []string{
		"#######...",
		"#.....#...",
		"#.....#.#.",
		"#.....####",
		"#.#...#.#.",
		"#.....#...",
		"#.....#...",
		"#.....#...",
		"#######...",
	}},
	{component: "SoundEmitter", color: soundMarkerColor, glyph: []string{
		"....#.....",
		"...##..#..",
		"####...#.#",
		"####.#.#.#",
		"####.#.#.#",
		"####...#.#",
		"...##..#..",
		"....#.....",
	}},
	{component: CameraZoneKey, color: cameraFrameColor, glyph: []string{
		"###....###",
		"#........#",
		"#..###...#",
		"..######..",
		"..######..",
		"#..###...#",
		"#........#",
		"###....###",
	}},
	{component: "CameraTarget", color: color.RGBA{R: 230, G: 120, B: 220, A: 255}, glyph: []string{
		"...####...",
		"..#....#..",
		".#......#.",
		"#...##...#",
		"#...##...#",
		".#......#.",
		"..#....#..",
		"...####...",
	}},
	{component: "Collider", color: colliderMarkerColor, glyph: []string{
		"##.##.##.#",
		"#........#",
		"..........",
		"#........#",
		"#........#",
		"..........",
		"#........#",
		"##.##.##.#",
	}},
	{component: "Script", color: color.RGBA{R: 240, G: 220, B: 90, A: 255}, glyph: []string{
		"..#....#..",
		".#......#.",
		".#......#.",
		"#........#",
		".#......#.",
		".#......#.",
		"..#....#..",
	}},
}

// unknownMarkerIcon is the icon of an object no entry of markerIcons
// matches: a question mark, for an empty Object as for one whose art draws
// nothing (a label without text, a hidden sprite).
var unknownMarkerIcon = markerIcon{color: plainMarkerColor, glyph: []string{
	"..####..",
	".##..##.",
	".....##.",
	"....##..",
	"...##...",
	"...##...",
	"........",
	"...##...",
}}

// markerIconFor returns the icon of the entity e of w.
func markerIconFor(w *ecs.World, e ecs.Entity) markerIcon {
	for _, ic := range markerIcons {
		c, ok := god.LookupComponent("", ic.component)
		if ok && w.HasComp(e, c.RuntimeID) {
			return ic
		}
	}
	return unknownMarkerIcon
}

// width is the width of the glyph, in glyph pixels.
func (ic markerIcon) width() int { return len(ic.glyph[0]) }

// drawMarkerIcon draws ic centered at the window point (x, y): a dark
// square badge of side markerPx (the area that picks the object) with a
// border in the icon's color, and the glyph in that color, each glyph pixel
// px window pixels wide. The badge keeps the icon readable on any
// background.
func (s *Session) drawMarkerIcon(screen ebiten.FinalScreen, ic markerIcon, x, y, px float32) {
	side := markerPx * px
	left, top := x-side/2, y-side/2
	s.fillRect(screen, left, top, side, side, markerBadgeColor)
	s.fillRect(screen, left, top, side, px, ic.color)
	s.fillRect(screen, left, top+side-px, side, px, ic.color)
	s.fillRect(screen, left, top, px, side, ic.color)
	s.fillRect(screen, left+side-px, top, px, side, ic.color)
	gx := x - float32(ic.width()/2)*px
	gy := y - float32(len(ic.glyph)/2)*px
	for row, line := range ic.glyph {
		for col := range len(line) {
			if line[col] == '#' {
				s.fillRect(screen, gx+float32(col)*px, gy+float32(row)*px, px, px, ic.color)
			}
		}
	}
}

// markerBadgeColor is the fill of a marker icon's badge.
var markerBadgeColor = color.RGBA{R: 20, G: 22, B: 30, A: 220}
