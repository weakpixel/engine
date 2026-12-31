package editor

import (
	"bytes"
	"cmp"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/weakpixel/engine/gfx"
)

// This file draws the labels of the world's overview: the name of each room
// and its size in tiles, above the room. They keep their size on screen at
// every zoom, and give way to each other when rooms get small.

// The sizes of a room label, in gizmo pixels.
const (
	// roomNameSize and roomCellsSize are the font sizes of its two lines.
	roomNameSize  = 18
	roomCellsSize = 14
	// roomLabelPad is the space between the text and the sides of its plate.
	roomLabelPad = 4
	// roomLabelGap is the space between the plate and the room, so that the
	// handles of a selected room do not cover the text, and to the label of
	// the next room.
	roomLabelGap = 4
)

// maxTextImages bounds [textImages]: a resize drag makes a new text per step,
// so past this the cache starts over instead of growing without limit.
const maxTextImages = 512

var (
	roomLabelPlate = color.RGBA{A: 200}
	roomCellsColor = color.RGBA{R: 200, G: 210, B: 220, A: 255}
)

// roomLabel is the label of one room, laid out in window pixels.
type roomLabel struct {
	// name and cells are the lines; one that has no space is "".
	name, cells string
	// rect is the plate behind the lines.
	rect gfx.Rect
}

// cellsText is a room's size in cells, "20 × 12". A room off the tile grid
// has a fraction, rounded to two digits.
func cellsText(size, cell gfx.Vec2) string {
	n := func(size, cell float32) string {
		return strconv.FormatFloat(math.Round(float64(size/cell)*100)/100, 'f', -1, 64)
	}
	return n(size.X, cell.X) + " × " + n(size.Y, cell.Y)
}

// roomLabels lays out the labels of the overview's rooms, the selected
// room's last, so that it draws over the others. A label has the width up
// to the next label on its right. When that is too narrow, the size loses
// its unit and then goes, and the name is cut with "…". A room lower on
// screen than its label has no size, and one lower than the name no label,
// or the labels of stacked rooms would cover each other. The selected room
// always has its whole label.
func (s *Session) roomLabels() []roomLabel {
	v := s.world
	rooms, single := slices.Concat(v.rooms, v.created), v.singleRoom()
	slices.SortStableFunc(rooms, func(a, b Room) int {
		return cmp.Compare(btoi(a.ID == single), btoi(b.ID == single))
	})
	full := s.labelHeight(true)
	places := make([]gfx.Rect, len(rooms)) // where a whole label would start
	for i, r := range rooms {
		places[i] = s.labelPlace(r.Rect(), full)
	}
	labels := make([]roomLabel, 0, len(rooms))
	for i, r := range rooms {
		space := float32(math.Inf(1))
		selected := r.ID == single
		if !selected {
			for _, o := range places {
				if o.Min.X > places[i].Min.X && o.Min.Y < places[i].Max.Y && places[i].Min.Y < o.Max.Y {
					space = min(space, o.Min.X-places[i].Min.X-roomLabelGap*s.gizmoPx())
				}
			}
		}
		if l, ok := s.layoutRoomLabel(r, space, selected); ok {
			labels = append(labels, l)
		}
	}
	return labels
}

// layoutRoomLabel is the label of r in space window pixels of width; whole
// keeps both lines however low the room is. ok is false when not even the
// name has space.
func (s *Session) layoutRoomLabel(r Room, space float32, whole bool) (l roomLabel, ok bool) {
	room := s.windowRect(r.Rect())
	px := s.gizmoPx()
	space -= 2 * roomLabelPad * px
	nameFace, cellsFace := overlayFace(roomNameSize*px), overlayFace(roomCellsSize*px)
	if !whole && room.H() < s.labelHeight(false) {
		return l, false
	}
	if l.name = fitText(cmp.Or(r.Name, r.ID), nameFace, space); l.name == "" {
		return l, false
	}
	if whole || room.H() >= s.labelHeight(true) {
		size := cellsText(r.Size, s.world.tileSize)
		for _, t := range []string{size + " cells", size} {
			if textWidth(t, cellsFace) <= space {
				l.cells = t
				break
			}
		}
	}
	w := max(textWidth(l.name, nameFace), textWidth(l.cells, cellsFace)) + 2*roomLabelPad*px
	l.rect = s.labelPlace(r.Rect(), s.labelHeight(l.cells != ""))
	l.rect.Max.X = l.rect.Min.X + w
	return l, true
}

// labelPlace is where a label of height h window pixels goes for the world
// rectangle room: above its top left corner. Where that is outside the
// window, the label holds at the window's top and left edge while the room
// is in view. The result has no width.
func (s *Session) labelPlace(room gfx.Rect, h float32) gfx.Rect {
	r := s.windowRect(room)
	above := r.Min.Y - h - roomLabelGap*s.gizmoPx()
	y := max(above, min(0, r.Max.Y-h))
	x := r.Min.X
	if r.Max.X > 0 {
		x = max(x, 0)
	}
	return gfx.Rect{Min: gfx.Vec2{X: x, Y: y}, Max: gfx.Vec2{X: x, Y: y + h}}
}

// labelHeight is the height of a label's plate in window pixels, with the
// line of the size or only with the name.
func (s *Session) labelHeight(cells bool) float32 {
	px := s.gizmoPx()
	h := lineHeight(roomNameSize*px) + roomLabelPad*px
	if cells {
		h += lineHeight(roomCellsSize * px)
	}
	return h
}

// drawRoomLabels draws the labels of the overview's rooms, and the size of
// the room that a create drag draws out.
func (s *Session) drawRoomLabels(screen ebiten.FinalScreen) {
	px := s.gizmoPx()
	for _, l := range s.roomLabels() {
		s.drawRoomLabel(screen, l)
	}
	if s.mouse.mode != dragRoomCreate {
		return
	}
	r := s.newRoomRect()
	if r.W() <= 0 || r.H() <= 0 {
		return
	}
	l := roomLabel{cells: cellsText(r.Max.Sub(r.Min), s.world.tileSize) + " cells"}
	l.rect = s.labelPlace(r, lineHeight(roomCellsSize*px)+roomLabelPad*px)
	l.rect.Max.X += textWidth(l.cells, overlayFace(roomCellsSize*px)) + 2*roomLabelPad*px
	s.drawRoomLabel(screen, l)
}

// drawRoomLabel draws the plate of l and its lines.
func (s *Session) drawRoomLabel(screen ebiten.FinalScreen, l roomLabel) {
	px := s.gizmoPx()
	s.fillRect(screen, l.rect.Min.X, l.rect.Min.Y, l.rect.W(), l.rect.H(), roomLabelPlate)
	at := l.rect.Min.Add(gfx.Vec2{X: roomLabelPad * px, Y: roomLabelPad * px / 2})
	if l.name != "" {
		s.texts.draw(screen, l.name, roomNameSize*px, at, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		at.Y += lineHeight(roomNameSize * px)
	}
	if l.cells != "" {
		s.texts.draw(screen, l.cells, roomCellsSize*px, at, roomCellsColor)
	}
}

// overlaySource is the font of the text over the view: Go Regular, compiled
// in, so it needs no file.
var overlaySource = sync.OnceValue(func() *text.GoTextFaceSource {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		panic(fmt.Sprintf("editor: %v", err)) // the font is compiled in
	}
	return src
})

// overlayFace is the overlay font at size window pixels.
func overlayFace(size float32) *text.GoTextFace {
	return &text.GoTextFace{Source: overlaySource(), Size: float64(size)}
}

// lineHeight is the height of one line of the overlay font, in whole pixels.
func lineHeight(size float32) float32 {
	m := overlayFace(size).Metrics()
	return float32(math.Ceil(m.HAscent + m.HDescent))
}

// textWidth is the width of t in window pixels.
func textWidth(t string, face *text.GoTextFace) float32 {
	return float32(text.Advance(t, face))
}

// fitText returns t, or its longest beginning that fits width with a "…"
// behind it, or "" when not even one letter does.
func fitText(t string, face *text.GoTextFace, width float32) string {
	if textWidth(t, face) <= width {
		return t
	}
	letters := []rune(t)
	for n := len(letters) - 1; n > 0; n-- {
		if cut := strings.TrimRight(string(letters[:n]), " ") + "…"; textWidth(cut, face) <= width {
			return cut
		}
	}
	return ""
}

// textImages draws text on the final screen, which text.Draw cannot target:
// each text is rendered once, in white, to an image of its own. The zero
// value is ready to use.
type textImages struct {
	images map[textImage]*ebiten.Image
}

// textImage names one rendered text: the text and its size in window pixels.
type textImage struct {
	text string
	size float32
}

// draw draws t with its top left corner at the window pixel at. The place is
// rounded, because text between two pixels is blurred.
func (c *textImages) draw(screen ebiten.FinalScreen, t string, size float32, at gfx.Vec2, col color.RGBA) {
	key := textImage{t, size}
	img := c.images[key]
	if img == nil {
		if c.images == nil || len(c.images) >= maxTextImages {
			c.images = map[textImage]*ebiten.Image{}
		}
		face := overlayFace(size)
		img = ebiten.NewImage(max(int(math.Ceil(float64(textWidth(t, face)))), 1), int(lineHeight(size)))
		text.Draw(img, t, face, nil)
		c.images[key] = img
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Translate(math.Round(float64(at.X)), math.Round(float64(at.Y)))
	op.ColorScale.ScaleWithColor(col)
	screen.DrawImage(img, &op)
}

// btoi is 1 for true, so that a sort can put true last.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
