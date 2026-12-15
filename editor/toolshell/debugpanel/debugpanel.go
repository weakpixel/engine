// Package debugpanel draws a [toolshell.State] with debugui, in the native
// window of wpix-editor. It is the only package that imports debugui
// (besides tools/wpix-editor/internal/native, which wires it): the js/wasm build must not link
// it, so the user's module needs no go.sum entries for it. A host such as
// Studio draws the same state with its own widgets.
package debugpanel

import (
	"encoding/json"
	"image"
	"math"
	"slices"

	"github.com/ebitengine/debugui"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/xmath"
)

// The panel widths in UI pixels: the right panel is a quarter of the window
// up to maxRightWidth, the left one a fifth up to maxLeftWidth. The left
// panel is shown only from minTwoPanels on; a narrower window shows every
// section in the right one.
const (
	maxRightWidth = 280
	maxLeftWidth  = 220
	minTwoPanels  = 800
)

// rightTitle is the title of the right window when the left one holds the
// panel's own title; debugui tells windows apart by their titles.
const rightTitle = "Properties"

// listRowHeight is the height of one row of a collection in UI pixels: the
// height of a debugui button (18) plus the spacing between two rows (4).
// debugui makes a Panel as high as the row height of the current grid layout,
// so a list sets that height to its rows times this. listRows is how many
// rows it shows before it scrolls, and checkWidth the width of an item
// field's checkbox column.
const (
	listRowHeight = 22
	listRows      = 8
	checkWidth    = 24
)

// context is the part of *debugui.Context the panel uses; the test
// implements it to check the mapping without a window.
type context interface {
	Header(label string, initialExpansion bool, f func())
	TreeNode(label string, f func())
	IDScope(name string, f func())
	SetGridLayout(widths []int, heights []int)
	Text(text string)
	NumberFieldF(value *float64, step float64, digits int) debugui.EventHandler
	SliderF(value *float64, low, high float64, step float64, digits int) debugui.EventHandler
	Checkbox(state *bool, label string) debugui.EventHandler
	Dropdown(selectedIndex *int, options []string) debugui.EventHandler
	Panel(f func(layout debugui.ContainerLayout))
	TextField(buf *string) debugui.EventHandler
	Button(text string) debugui.EventHandler
	GridCell(f func(bounds image.Rectangle))
	DrawOnlyWidget(f func(screen *ebiten.Image))
}

// Panel is a [toolshell.Renderer] drawing with debugui.
type Panel struct {
	ui     debugui.DebugUI
	size   image.Point
	screen *ebiten.Image
	scale  int // the UI scale of the last Update
	// left and right are the panel widths of the last Update in UI pixels,
	// 0 for a window not shown.
	left, right int
	fields      map[string]*state
	pick        colorPicker
	// pointer reads the mouse for the color picker; tests replace it.
	pointer pointer
}

// New returns a panel renderer.
func New() *Panel { return &Panel{fields: map[string]*state{}, pointer: ebitenPointer} }

// state is a widget's value as the user is editing it. debugui edits through
// pointers, so it must outlive a tick; it is replaced when the tool's value
// changes.
type state struct {
	seen json.RawMessage // the panel's value the fields below came from
	num  float64
	rng  [2]float64
	pick picker
	on   bool
	idx  int
	text string
}

// Insets implements [toolshell.Renderer]. The logical screen is the
// physical screen (see tools/wpix-editor/internal/native), so the
// widths are in physical pixels: the UI pixels times the UI scale.
func (p *Panel) Insets() (left, right int) {
	return p.scale * p.left, p.scale * p.right
}

// insets returns the widths in UI pixels of the left and right panels of a
// window windowW UI pixels wide (0 when not known yet), for a panel with
// left and right sections. A left panel that does not fit makes the right
// one show every section.
func insets(windowW int, hasLeft, hasRight bool) (left, right int) {
	lw, rw := min(windowW/5, maxLeftWidth), min(windowW/4, maxRightWidth)
	if windowW == 0 {
		lw, rw = maxLeftWidth, maxRightWidth
	}
	if hasLeft && (windowW == 0 || windowW >= minTwoPanels) {
		left = lw
	}
	if hasRight || (hasLeft && left == 0) {
		right = rw
	}
	return left, right
}

// leftGroups are the groups the left panel holds besides those with a
// collection: the view settings, the playback and what content is picked
// from. This is the debug panel's own layout policy, keyed on group IDs like
// a host's promotions; an unknown group goes to the right.
var leftGroups = map[string]bool{
	"view": true, "playback": true, "preview": true, "frames": true, "info": true, "show": true,
	"layers": true, "objects": true, "levels": true,
}

// collapsedGroups start collapsed; a header keeps what the user chose.
var collapsedGroups = map[string]bool{"advanced": true, "save": true, "about": true}

// onLeft reports whether g goes in the left panel.
func onLeft(g toolshell.Group) bool {
	return leftGroups[g.ID] || slices.ContainsFunc(g.Controls, func(c toolshell.Control) bool {
		return c.Kind == toolshell.KindCollection
	})
}

// split returns the groups of st on the left and the others, in their
// order, as two states with the title of st. The status and the problems go
// to the right one, or to the left one when the right one has no groups.
func split(st toolshell.State) (left, right toolshell.State) {
	left = toolshell.State{Title: st.Title}
	right = toolshell.State{Title: st.Title}
	for _, g := range st.Groups {
		if onLeft(g) {
			left.Groups = append(left.Groups, g)
		} else {
			right.Groups = append(right.Groups, g)
		}
	}
	if len(right.Groups) == 0 && len(left.Groups) > 0 {
		left.Status, left.Problems = st.Status, st.Problems
	} else {
		right.Status, right.Problems = st.Status, st.Problems
	}
	return left, right
}

// Update implements [toolshell.Renderer]. Both windows are built in one
// debugui update, so the captured flag covers both.
func (p *Panel) Update(st toolshell.State, set func(id string, v json.RawMessage), invoke func(command string, args json.RawMessage)) bool {
	scale, size := metrics()
	if size != p.size {
		// debugui windows cannot be resized, so a new size starts a new UI.
		p.size = size
		p.ui = debugui.DebugUI{}
	}
	p.scale = scale
	left, right := split(st)
	p.left, p.right = insets(p.size.X, len(left.Groups) > 0, len(right.Groups) > 0 || len(right.Problems) > 0)
	if p.left == 0 {
		right = st // too narrow for two panels: one, with every group
	} else if p.right > 0 {
		right.Title = rightTitle
	}
	captured, err := p.ui.Update(func(ctx *debugui.Context) error {
		ctx.SetScale(scale)
		if p.left > 0 {
			ctx.Window(left.Title, image.Rect(0, 0, p.left, p.size.Y), func(debugui.ContainerLayout) {
				p.Build(ctx, left, set, invoke)
			})
		}
		if p.right > 0 {
			ctx.Window(right.Title, image.Rect(p.size.X-p.right, 0, p.size.X, p.size.Y), func(debugui.ContainerLayout) {
				p.Build(ctx, right, set, invoke)
			})
		}
		return nil
	})
	if err != nil {
		panic("debugpanel: " + err.Error())
	}
	return captured != 0
}

// metrics returns the whole-number scale debugui draws its UI at and the
// window size in the UI's own pixels. On a HiDPI display the UI is drawn
// scale times larger on the physical screen, and debugui reads the cursor as a
// physical position and divides it by the scale, so the layout is in
// physical pixels divided by the scale. The shell's logical screen is the
// physical screen, which makes the cursor Ebiten reports a physical position.
func metrics() (scale int, size image.Point) {
	f := ebiten.Monitor().DeviceScaleFactor()
	scale = max(1, int(math.Round(f)))
	w, h := ebiten.WindowSize()
	return scale, image.Pt(int(float64(w)*f)/scale, int(float64(h)*f)/scale)
}

// Render draws the UI into the panel's offscreen image. Call it from the
// game's Draw, before Ebiten draws the final screen: debugui draws into an
// *ebiten.Image (the final screen is not one), and rendering an offscreen
// image in the middle of DrawFinalScreen, between draws to the final screen,
// blanked everything drawn before it on macOS (Metal).
func (p *Panel) Render() {
	scale, ui := metrics()
	size := image.Pt(ui.X*scale, ui.Y*scale)
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	if p.screen == nil || p.screen.Bounds().Size() != size {
		p.screen = ebiten.NewImage(size.X, size.Y)
	}
	p.screen.Clear()
	p.ui.Draw(p.screen)
}

// Draw implements [toolshell.Renderer]: it copies the strips of the image
// [Panel.Render] drew that hold the panels onto the final screen. Only the
// strips are copied, so the viewport between them stays as drawn.
func (p *Panel) Draw(screen ebiten.FinalScreen) {
	if p.screen == nil {
		return
	}
	scale, ui := metrics()
	clip := screen.Bounds().Intersect(p.screen.Bounds())
	for _, strip := range []image.Rectangle{
		image.Rect(0, 0, scale*p.left, scale*ui.Y),
		image.Rect(scale*(ui.X-p.right), 0, scale*ui.X, scale*ui.Y),
	} {
		strip = strip.Intersect(clip)
		if strip.Empty() {
			continue
		}
		var op ebiten.DrawImageOptions
		op.GeoM.Translate(float64(strip.Min.X), float64(strip.Min.Y))
		screen.DrawImage(p.screen.SubImage(strip).(*ebiten.Image), &op)
	}
}

// Build calls ctx for every group and control of st; set receives a changed
// value and invoke a command. It is the mapping: number to NumberFieldF
// (SliderF with both bounds), range to two of those on one row, color to a
// swatch with an Edit button that opens a color picker (see colorField),
// asset to a Dropdown of the keys (the first entry is none), boolean to
// Checkbox, enum to Dropdown, text to TextField, action to Button, readout
// (and a read-only or disabled value) to Text, collection to a list (see
// collectionField). Hidden controls are left out, and a control of a kind
// it does not know shows its raw value, read-only. The problems are a
// Problems header, then the status line.
func (p *Panel) Build(ctx context, st toolshell.State, set func(id string, v json.RawMessage), invoke func(command string, args json.RawMessage)) {
	for _, g := range st.Groups {
		ctx.IDScope(g.ID, func() {
			ctx.Header(g.Label, !collapsedGroups[g.ID], func() {
				for _, c := range g.Controls {
					if !c.Hidden {
						ctx.IDScope(c.ID, func() { p.control(ctx, c, set, invoke) })
					}
				}
			})
		})
	}
	if len(st.Problems) > 0 {
		ctx.IDScope("problems", func() {
			ctx.Header("Problems", true, func() {
				ctx.SetGridLayout([]int{-1}, nil)
				for _, pr := range st.Problems {
					ctx.Text(pr.Level + ": " + pr.Message)
				}
			})
		})
	}
	if st.Status != "" {
		ctx.SetGridLayout([]int{-1}, nil)
		ctx.Text(st.Status)
	}
}

// control draws one control and calls set or invoke when the user used it.
func (p *Panel) control(ctx context, c toolshell.Control, set func(string, json.RawMessage), invoke func(string, json.RawMessage)) {
	st := p.stateOf(c)
	if c.Kind == toolshell.KindCollection {
		p.collectionField(ctx, c, st, set, invoke)
		return
	}
	ctx.SetGridLayout([]int{0, -1}, nil)
	switch {
	case c.Kind == toolshell.KindAction:
		ctx.Text("")
		if c.Disabled {
			ctx.Text(c.Label)
			return
		}
		ctx.Button(c.Label).On(func() { invoke(c.ID, nil) })
		return
	case c.Kind == toolshell.KindReadout, c.Readonly, c.Disabled:
		ctx.Text(c.Label)
		ctx.Text(valueText(c))
		return
	}
	switch c.Kind {
	case toolshell.KindRange:
		ctx.SetGridLayout([]int{0, -1, -1}, nil)
	case toolshell.KindColor:
		ctx.SetGridLayout([]int{0, -1, editWidth}, nil)
	}
	ctx.Text(c.Label)
	switch c.Kind {
	case toolshell.KindRange:
		p.rangeField(ctx, c, st, set)
	case toolshell.KindColor:
		p.colorField(ctx, c, st, set)
	case toolshell.KindAsset:
		opts := append([]string{"(none)"}, optionLabels(c.Options)...)
		ctx.Dropdown(&st.idx, opts).On(func() {
			key := ""
			if st.idx > 0 && st.idx <= len(c.Options) {
				key = c.Options[st.idx-1].ID
			}
			set(c.ID, mustMarshal(key))
		})
	case toolshell.KindNumber:
		step := 1.0
		if c.Step != nil {
			step = *c.Step
		}
		h := slider(ctx, c, &st.num, step)
		h.On(func() {
			st.num = bound(c, st.num)
			set(c.ID, numberJSON(st.num, c.Digits))
		})
	case toolshell.KindBoolean:
		ctx.Checkbox(&st.on, "").On(func() { set(c.ID, mustMarshal(st.on)) })
	case toolshell.KindEnum:
		ctx.Dropdown(&st.idx, optionLabels(c.Options)).On(func() {
			if st.idx >= 0 && st.idx < len(c.Options) {
				set(c.ID, mustMarshal(c.Options[st.idx].ID))
			}
		})
	case toolshell.KindText:
		ctx.TextField(&st.text).On(func() { set(c.ID, mustMarshal(st.text)) })
	default:
		ctx.Text(string(c.Value)) // an unknown kind: its raw value, read-only
	}
}

// valueText is a control's value as text: a string as is, an enum as its
// option's label, anything else as JSON.
func valueText(c toolshell.Control) string {
	if c.Kind == toolshell.KindEnum {
		if i := c.Index(); i >= 0 {
			return optionLabels(c.Options)[i]
		}
	}
	var s string
	if json.Unmarshal(c.Value, &s) == nil {
		return s
	}
	return string(c.Value)
}

// optionLabels are the labels of options, the ID where one has none.
func optionLabels(opts []toolshell.Option) []string {
	out := make([]string, len(opts))
	for i, o := range opts {
		out[i] = o.Label
		if o.Label == "" {
			out[i] = o.ID
		}
	}
	return out
}

// collectionField draws a collection as a full-width list: the label on its
// own line, then a scrollable panel of up to listRows rows, one button per
// item with a checkbox per boolean item field after it. The selected item is
// marked with "> ". A click on another item selects it; a click on the
// selected one clears the selection (a tool that always has one keeps it).
// Under the list are the item commands of the selected item, [MoveCommand]
// as Up and Down.
func (p *Panel) collectionField(ctx context, c toolshell.Control, st *state, set func(string, json.RawMessage), invoke func(string, json.RawMessage)) {
	var bools []toolshell.Control
	for _, f := range c.ItemFields {
		if f.Kind == toolshell.KindBoolean && !f.Hidden {
			bools = append(bools, f)
		}
	}
	widths := []int{-1}
	for range bools {
		widths = append(widths, checkWidth)
	}
	ctx.SetGridLayout([]int{-1}, nil)
	ctx.Text(c.Label)
	ctx.SetGridLayout([]int{-1}, []int{max(1, min(listRows, len(c.Items))) * listRowHeight})
	ctx.Panel(func(debugui.ContainerLayout) {
		ctx.SetGridLayout(widths, nil)
		for _, it := range c.Items {
			mark := "  "
			if it.ID == st.text {
				mark = "> "
			}
			ctx.IDScope(it.ID, func() {
				ctx.Button(mark + it.Label).On(func() {
					sel := it.ID
					if it.ID == st.text {
						sel = ""
					}
					st.text = sel
					set(c.ID, mustMarshal(sel))
				})
				for _, f := range bools {
					on := false
					_ = json.Unmarshal(it.Values[f.ID], &on)
					ctx.IDScope(f.ID, func() {
						ctx.Checkbox(&on, "").On(func() {
							set(c.ID, mustMarshal(toolshell.ItemValue{Item: it.ID, Field: f.ID, Value: mustMarshal(on)}))
						})
					})
				}
			})
		}
	})
	if st.text == "" || len(c.ItemCommands) == 0 {
		return
	}
	pos := slices.IndexFunc(c.Items, func(it toolshell.Item) bool { return it.ID == st.text })
	ctx.SetGridLayout([]int{-1, -1}, nil)
	for _, cmd := range c.ItemCommands {
		command := c.ID + "." + cmd.ID
		if cmd.ID != toolshell.MoveCommand {
			ctx.Button(cmd.Label).On(func() { invoke(command, mustMarshal(toolshell.ItemArgs{Item: st.text})) })
			continue
		}
		for _, mv := range []struct {
			label string
			to    int
		}{{"Up", pos - 1}, {"Down", pos + 1}} {
			if mv.to >= 0 && mv.to < len(c.Items) {
				ctx.Button(mv.label).On(func() { invoke(command, mustMarshal(toolshell.ItemArgs{Item: st.text, To: mv.to})) })
			}
		}
	}
}

// rangeField draws the low and high of a range on one row. Dragging one end
// past the other pushes the other end along, so the pair never crosses.
func (p *Panel) rangeField(ctx context, f toolshell.Control, st *state, set func(string, json.RawMessage)) {
	step := 1.0
	if f.Step != nil {
		step = *f.Step
	}
	send := func() {
		if f.Digits == 0 {
			set(f.ID, mustMarshal([2]int64{int64(st.rng[0] + 0.5), int64(st.rng[1] + 0.5)}))
			return
		}
		set(f.ID, mustMarshal(st.rng))
	}
	ctx.IDScope("lo", func() {
		slider(ctx, f, &st.rng[0], step).On(func() {
			st.rng[0] = bound(f, st.rng[0])
			st.rng[1] = max(st.rng[1], st.rng[0])
			send()
		})
	})
	ctx.IDScope("hi", func() {
		slider(ctx, f, &st.rng[1], step).On(func() {
			st.rng[1] = bound(f, st.rng[1])
			st.rng[0] = min(st.rng[0], st.rng[1])
			send()
		})
	})
}

// slider returns the handler of a number field: a slider when both bounds
// are set, a number field otherwise.
func slider(ctx context, f toolshell.Control, v *float64, step float64) debugui.EventHandler {
	if f.Min != nil && f.Max != nil {
		return ctx.SliderF(v, *f.Min, *f.Max, step, f.Digits)
	}
	return ctx.NumberFieldF(v, step, f.Digits)
}

// bound keeps v inside the bounds of f that are set: a number field with
// only Min (dragged or typed) must not go below it.
func bound(f toolshell.Control, v float64) float64 {
	if f.Min != nil {
		v = max(v, *f.Min)
	}
	if f.Max != nil {
		v = min(v, *f.Max)
	}
	return v
}

// stateOf returns the editing state of c, refreshed from the state when the
// tool's value changed since the last tick (so typing is not overwritten).
func (p *Panel) stateOf(c toolshell.Control) *state {
	st := p.fields[c.ID]
	if st == nil {
		st = &state{}
		p.fields[c.ID] = st
	}
	if string(st.seen) != string(c.Value) {
		st.seen = c.Value
		switch c.Kind {
		case toolshell.KindNumber:
			_ = json.Unmarshal(c.Value, &st.num)
		case toolshell.KindBoolean:
			_ = json.Unmarshal(c.Value, &st.on)
		case toolshell.KindEnum:
			st.idx = max(c.Index(), 0)
		case toolshell.KindText, toolshell.KindCollection:
			_ = json.Unmarshal(c.Value, &st.text)
		case toolshell.KindRange:
			var v []float64
			if json.Unmarshal(c.Value, &v) == nil && len(v) == 2 {
				st.rng = [2]float64{v[0], v[1]}
			}
		case toolshell.KindColor:
			var v string
			_ = json.Unmarshal(c.Value, &v)
			col, _ := parseHex(v) // a bad value is transparent black
			st.pick.load(col)
		case toolshell.KindAsset:
			var v string
			_ = json.Unmarshal(c.Value, &v)
			st.idx = slices.IndexFunc(c.Options, func(o toolshell.Option) bool { return o.ID == v }) + 1
		}
	}
	return st
}

// numberJSON is a number as Set receives it: an integer when digits is 0.
func numberJSON(v float64, digits int) json.RawMessage {
	if digits == 0 {
		return mustMarshal(int64(v + 0.5*xmath.Sign(v)))
	}
	return mustMarshal(v)
}

func mustMarshal(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic("debugpanel: " + err.Error())
	}
	return b
}

// shortKeyLen is how many runes of an asset key the narrow panel shows.
const shortKeyLen = 22

// shortKeys shortens long asset keys for the dropdown by cutting their
// start ("…/hit/spark.png"), so the file name stays readable. A cut label
// that would collide with another one keeps its full key.
func shortKeys(keys []string) []string {
	out := make([]string, len(keys))
	seen := map[string]int{}
	for i, k := range keys {
		out[i] = k
		if r := []rune(k); len(r) > shortKeyLen {
			out[i] = "…" + string(r[len(r)-shortKeyLen+1:])
		}
		seen[out[i]]++
	}
	for i, k := range keys {
		if seen[out[i]] > 1 {
			out[i] = k
		}
	}
	return out
}
