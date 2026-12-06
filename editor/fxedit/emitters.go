package fxedit

import (
	"fmt"
	"slices"

	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/particles/fxfile"
	"github.com/weakpixel/engine/xmath"
)

// Ids of the emitter list section. Select, mute, show and solo change what
// the panel and the preview show, never the document.
//
// The ids that end in a row act on the emitter their value names, not on the
// selected one, so a host can draw buttons in every row of the list:
// IDEmitterShow and IDEmitterSoloRow take {"row": i, "on": bool},
// IDEmitterDupRow and IDEmitterDelRow take {"row": i}, and IDEmitterMove
// takes [from, to].
const (
	IDEmitterSel   = "emitter.sel"
	IDEmitterAdd   = "emitter.add"
	IDEmitterDup   = "emitter.dup"
	IDEmitterDel   = "emitter.del"
	IDEmitterUp    = "emitter.up"
	IDEmitterDown  = "emitter.down"
	IDEmitterName  = "emitter.name"
	IDEmitterLayer = "emitter.layer"
	IDEmitterMute  = "emitter.mute"
	IDEmitterSolo  = "emitter.solo"
	IDEmitterReset = "emitter.reset"

	IDEmitterShow    = "emitter.show"
	IDEmitterSoloRow = "emitter.solo.row"
	IDEmitterDupRow  = "emitter.dup.row"
	IDEmitterDelRow  = "emitter.del.row"
	IDEmitterMove    = "emitter.move"
)

// Playback is how one emitter plays in the preview. It is never saved.
type Playback struct {
	// Muted leaves the emitter out of the preview.
	Muted bool
	// Solo plays the emitter alone, whether it is muted or not. At most one
	// emitter is soloed.
	Solo bool
}

// rowValue is the value of the row ids.
type rowValue struct {
	Row int  `json:"row"`
	On  bool `json:"on"`
}

// textOf returns the document text of a list of emitters.
func textOf(ems []Emitter) []byte {
	return fxfile.Encode(fxfile.Spec{Emitters: ems})
}

// previewText is the text the preview plays: the soloed emitter while one
// is soloed, else the emitters that are not muted. With all of them muted
// it plays one that spawns nothing.
func (s *State) previewText() []byte {
	var ems []Emitter
	solo, soloed := s.Soloed()
	for i, em := range s.Ems {
		if soloed && i == solo || !soloed && !s.muted(i) {
			ems = append(ems, em)
		}
	}
	if len(ems) == 0 {
		ems = []Emitter{{}}
	}
	return textOf(ems)
}

func (s *State) muted(i int) bool { return i < len(s.Play) && s.Play[i].Muted }

// Soloed returns the index of the soloed emitter; ok is false when none is.
func (s *State) Soloed() (i int, ok bool) {
	for i, v := range s.Play {
		if v.Solo && i < len(s.Ems) {
			return i, true
		}
	}
	return 0, false
}

// Capacity is the pool size of the whole effect, the sum over its emitters.
func (s *State) Capacity() uint16 {
	n := 0
	for _, em := range s.Ems {
		c := int(em.Max)
		if c == 0 {
			c = 256
		}
		n += c
	}
	return uint16(min(n, 65535))
}

// emitterLabel names emitter i in the dropdown: its position and name.
func (s *State) emitterLabel(i int) string {
	if n := s.Ems[i].Name; n != "" {
		return fmt.Sprintf("%d %s", i+1, n)
	}
	return fmt.Sprintf("%d Emitter", i+1)
}

// setList replaces the emitters, selection and visibility in one document
// edit.
func (s *State) setList(ems []Emitter, sel int, vis []Playback) error {
	s.Ems, s.Sel, s.Play = ems, xmath.Clamp(sel, 0, len(ems)-1), vis
	s.Em, s.Loaded = s.Ems[s.Sel], true
	s.Rev++
	if s.edit != nil {
		s.edit(textOf(ems))
	}
	return nil
}

// setEmitter edits the selected emitter.
func (s *State) setEmitter(next Emitter) error {
	ems := slices.Clone(s.Ems)
	if len(ems) == 0 {
		ems = []Emitter{next}
	} else {
		ems[s.Sel] = next
	}
	return s.setList(ems, s.Sel, s.Play)
}

// emitterAction handles the ids of the emitter list; ok is false for any
// other id.
func (s *State) emitterAction(id string, v []byte) (ok bool, err error) {
	switch id {
	case IDEmitterSel:
		var i int
		if err := unmarshal(v, &i); err != nil {
			return true, err
		}
		if i < 0 || i >= len(s.Ems) {
			return true, fmt.Errorf("fx: no emitter %d", i)
		}
		s.Sel, s.Em = i, s.Ems[i]
		return true, nil
	case IDEmitterMute:
		var m bool
		if err := unmarshal(v, &m); err != nil {
			return true, err
		}
		s.setMute(s.Sel, m)
		return true, nil
	case IDEmitterSolo:
		// Solo the selected emitter, or end the solo when it is soloed.
		solo, ok := s.Soloed()
		s.setSolo(s.Sel, !ok || solo != s.Sel)
		return true, nil
	case IDEmitterShow, IDEmitterSoloRow:
		var r rowValue
		if err := s.row(v, &r); err != nil {
			return true, err
		}
		if id == IDEmitterShow {
			s.setMute(r.Row, !r.On)
		} else {
			s.setSolo(r.Row, r.On)
		}
		return true, nil
	case IDEmitterDupRow, IDEmitterDelRow:
		var r rowValue
		if err := s.row(v, &r); err != nil {
			return true, err
		}
		if id == IDEmitterDupRow {
			return true, s.duplicate(r.Row)
		}
		return true, s.remove(r.Row)
	case IDEmitterMove:
		var ft [2]int
		if err := unmarshal(v, &ft); err != nil {
			return true, err
		}
		return true, s.move(ft[0], ft[1])
	case IDEmitterReset:
		// Back to the effect a new document starts with: one emitter, no
		// mutes.
		return true, s.setList([]Emitter{Presets()[DefaultPreset].Emitters[0]}, 0, nil)
	case IDEmitterName:
		var name string
		if err := unmarshal(v, &name); err != nil {
			return true, err
		}
		next := s.Em
		next.Name = name
		return true, s.setEmitter(next)
	case IDEmitterLayer:
		var l float64
		if err := unmarshal(v, &l); err != nil {
			return true, err
		}
		next := s.Em
		next.Layer = int16(xmath.Clamp(int(l), -128, 127))
		return true, s.setEmitter(next)
	case IDEmitterAdd:
		return true, s.insert(len(s.Ems), Presets()[DefaultPreset].Emitters[0])
	case IDEmitterDup:
		return true, s.duplicate(s.Sel)
	case IDEmitterDel:
		return true, s.remove(s.Sel)
	case IDEmitterUp, IDEmitterDown:
		to := s.Sel - 1
		if id == IDEmitterDown {
			to = s.Sel + 1
		}
		if to < 0 || to >= len(s.Ems) {
			return true, nil
		}
		return true, s.move(s.Sel, to)
	}
	return false, nil
}

// row reads the value of a row id and checks that the row exists.
func (s *State) row(v []byte, r *rowValue) error {
	if err := unmarshal(v, r); err != nil {
		return err
	}
	if r.Row < 0 || r.Row >= len(s.Ems) {
		return fmt.Errorf("fx: no emitter %d", r.Row)
	}
	return nil
}

// insert adds em at index at and selects it.
func (s *State) insert(at int, em Emitter) error {
	if len(s.Ems) >= fxfile.MaxEmitters {
		return fmt.Errorf("fx: an effect holds at most %d emitters", fxfile.MaxEmitters)
	}
	ems := slices.Insert(slices.Clone(s.Ems), at, em)
	return s.setList(ems, at, slices.Insert(s.paddedPlay(), at, Playback{}))
}

// duplicate inserts a copy of emitter i after it and selects the copy. The
// copy plays: it is neither muted nor soloed.
func (s *State) duplicate(i int) error {
	return s.insert(i+1, s.Ems[i])
}

// remove deletes emitter i; the selection stays on the same emitter, or
// moves to its neighbor when i was selected.
func (s *State) remove(i int) error {
	if len(s.Ems) < 2 {
		return fmt.Errorf("fx: an effect needs at least one emitter")
	}
	sel := s.Sel
	if sel > i {
		sel--
	}
	ems := slices.Delete(slices.Clone(s.Ems), i, i+1)
	return s.setList(ems, min(sel, len(ems)-1), slices.Delete(s.paddedPlay(), i, i+1))
}

// move puts emitter from at index to, shifting the ones between, in one
// document edit. Selection and visibility follow their emitters. Moving an
// emitter onto itself changes nothing.
func (s *State) move(from, to int) error {
	if from < 0 || from >= len(s.Ems) || to < 0 || to >= len(s.Ems) {
		return fmt.Errorf("fx: cannot move emitter %d to %d", from, to)
	}
	if from == to {
		return nil
	}
	order := make([]int, len(s.Ems)) // order[new] = old index
	for i := range order {
		order[i] = i
	}
	order = slices.Insert(slices.Delete(order, from, from+1), to, from)
	vis := s.paddedPlay()
	ems, nplay, sel := make([]Emitter, len(order)), make([]Playback, len(order)), 0
	for n, o := range order {
		ems[n], nplay[n] = s.Ems[o], vis[o]
		if o == s.Sel {
			sel = n
		}
	}
	return s.setList(ems, sel, nplay)
}

// paddedPlay returns a copy of the visibility with one entry per emitter.
func (s *State) paddedPlay() []Playback {
	v := make([]Playback, len(s.Ems))
	copy(v, s.Play)
	return v
}

func (s *State) setMute(i int, m bool) {
	if s.muted(i) == m {
		return
	}
	s.Play = s.paddedPlay()
	s.Play[i].Muted = m
	s.Rev++ // the preview plays the unmuted emitters
}

// setSolo solos emitter i, which ends the solo of any other, or ends its
// solo.
func (s *State) setSolo(i int, on bool) {
	vis := s.paddedPlay()
	for j := range vis {
		vis[j].Solo = on && j == i
	}
	if slices.Equal(vis, s.paddedPlay()) {
		return
	}
	s.Play = vis
	s.Rev++
}

func (s *State) emittersSection() toolshell.Section {
	labels := make([]string, len(s.Ems))
	for i := range labels {
		labels[i] = s.emitterLabel(i)
	}
	fields := []toolshell.Field{
		toolshell.Dropdown(IDEmitterSel, "Emitter", s.Sel, labels...).AsList(emitterRows).
			WithRows(s.listRows()...).WithThumbs(s.rowThumbs()),
		toolshell.Button(IDEmitterAdd, "Add").WithHint("Add an emitter to the effect"),
		toolshell.Button(IDEmitterDup, "Duplicate"),
		toolshell.Button(IDEmitterDel, "Delete"),
		toolshell.Button(IDEmitterUp, "Move up").WithHint("Earlier emitters draw below later ones"),
		toolshell.Button(IDEmitterDown, "Move down"),
		toolshell.Checkbox(IDEmitterMute, "Mute", s.muted(s.Sel)).WithHint("Preview only, not saved"),
		toolshell.Button(IDEmitterReset, "Reset").WithHint("Remove all emitters and start over with one default emitter"),
		toolshell.Button(IDEmitterSolo, "Solo").WithHint("Play only the selected emitter; click again to end the solo"),
	}
	return toolshell.Section{ID: "emitters", Label: "Emitters", Side: toolshell.SideLeft, Fields: fields}
}

// listRows are the rows of the emitter list: each emitter's image, color
// and preview state.
func (s *State) listRows() []toolshell.ListRow {
	rows := make([]toolshell.ListRow, len(s.Ems))
	solo, soloed := s.Soloed()
	for i, em := range s.Ems {
		rows[i] = toolshell.ListRow{Image: em.Sprite, Tint: ColorHex(em.Color), Hidden: s.muted(i), Solo: soloed && i == solo}
	}
	return rows
}

// rowThumbs are the thumbnails of the built-in images the emitters use,
// only those: the panel is sent after every change.
func (s *State) rowThumbs() map[string]string {
	all := builtinThumbs()
	used := map[string]string{}
	for _, em := range s.Ems {
		if uri, ok := all[em.Sprite]; ok {
			used[em.Sprite] = uri
		}
	}
	return used
}

// emitterSection is the right section with the properties of the selected
// emitter that no other section holds: its name and draw layer.
func (s *State) emitterSection() toolshell.Section {
	return toolshell.Section{ID: "emitter", Label: "Emitter", Fields: []toolshell.Field{
		toolshell.Text(IDEmitterName, "Name", s.Em.Name),
		num(IDEmitterLayer, "Layer", float64(s.Em.Layer), 0).WithHint("Added to the component's Layer"),
	}}
}

// emitterRows is the rows the emitter list shows before it scrolls.
const emitterRows = 8
