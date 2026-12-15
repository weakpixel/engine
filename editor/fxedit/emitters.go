package fxedit

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/particles/fxfile"
	"github.com/weakpixel/engine/xmath"
)

// IDs of the emitters group, the well-known controls of the fx.emitters
// capability (doc/design/tool-protocol.md). The list's selection and its
// items' muted and solo fields change what the controls and the preview
// show, never the document.
const (
	IDEmitterList  = "emitter.list"
	IDEmitterAdd   = "emitter.add"
	IDEmitterName  = "emitter.name"
	IDEmitterLayer = "emitter.layer"
	IDEmitterReset = "emitter.reset"
)

// The item fields and commands of [IDEmitterList].
const (
	FieldMuted       = "muted"
	FieldSolo        = "solo"
	CommandDuplicate = "duplicate"
	CommandDelete    = "delete"
)

// Playback is how one emitter plays in the preview. It is never saved.
type Playback struct {
	// Muted leaves the emitter out of the preview.
	Muted bool
	// Solo plays the emitter alone, whether it is muted or not. At most one
	// emitter is soloed.
	Solo bool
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

// setList replaces the emitters, their item IDs, selection and visibility in
// one document edit.
func (s *State) setList(ems []Emitter, ids []string, sel int, vis []Playback) error {
	s.Ems, s.IDs, s.Sel, s.Play = ems, ids, xmath.Clamp(sel, 0, len(ems)-1), vis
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
	return s.setList(ems, s.itemIDs(), s.Sel, s.Play)
}

// itemIDs returns a copy of the item IDs, one per emitter: the IDs the
// list had, or new ones when the emitters were replaced by a document of
// another length.
func (s *State) itemIDs() []string {
	if len(s.IDs) != len(s.Ems) {
		s.IDs = s.newIDs(len(s.Ems))
	}
	return slices.Clone(s.IDs)
}

// newIDs returns n item IDs never used in this session. An item ID is a
// runtime handle, never saved: a command names its emitter even after a
// reorder.
func (s *State) newIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		s.lastID++
		ids[i] = "e" + strconv.Itoa(s.lastID)
	}
	return ids
}

// emitterIndex returns the index of the emitter with item ID id.
func (s *State) emitterIndex(id string) (int, error) {
	if i := slices.Index(s.itemIDs(), id); i >= 0 {
		return i, nil
	}
	return 0, fmt.Errorf("fx: no emitter %q", id)
}

// setEmitterList applies a set of [IDEmitterList]: a selection, or the
// muted or solo field of one item. Selecting none keeps the selection: an
// effect always has a selected emitter.
func (s *State) setEmitterList(v []byte) error {
	sel, iv, isItem, err := toolshell.ParseCollectionSet(v)
	if err != nil {
		return err
	}
	if !isItem {
		if sel == "" {
			return nil
		}
		i, err := s.emitterIndex(sel)
		if err != nil {
			return err
		}
		s.Sel, s.Em = i, s.Ems[i]
		return nil
	}
	i, err := s.emitterIndex(iv.Item)
	if err != nil {
		return err
	}
	var on bool
	if err := unmarshal(iv.Value, &on); err != nil {
		return err
	}
	switch iv.Field {
	case FieldMuted:
		s.setMute(i, on)
	case FieldSolo:
		s.setSolo(i, on)
	default:
		return fmt.Errorf("fx: emitters have no field %q", iv.Field)
	}
	return nil
}

// emitterCommand runs a command of the emitters group or an item command of
// the list; ok is false for any other command.
func (s *State) emitterCommand(command string, args []byte) (ok bool, err error) {
	switch command {
	case IDEmitterAdd:
		return true, s.insert(len(s.Ems), Presets()[DefaultPreset].Emitters[0])
	case IDEmitterReset:
		// Back to the effect a new document starts with: one emitter, no
		// mutes.
		return true, s.setList([]Emitter{Presets()[DefaultPreset].Emitters[0]}, s.newIDs(1), 0, nil)
	}
	name, isItem := strings.CutPrefix(command, IDEmitterList+".")
	if !isItem {
		return false, nil
	}
	var a toolshell.ItemArgs
	if err := unmarshal(args, &a); err != nil {
		return true, err
	}
	i, err := s.emitterIndex(a.Item)
	if err != nil {
		return true, err
	}
	switch name {
	case CommandDuplicate:
		return true, s.duplicate(i)
	case CommandDelete:
		return true, s.remove(i)
	case toolshell.MoveCommand:
		return true, s.move(i, a.To)
	}
	return false, nil
}

// setEmitterField applies a value of the selected emitter's group; ok is
// false for any other id.
func (s *State) setEmitterField(id string, v []byte) (ok bool, err error) {
	switch id {
	case IDEmitterList:
		return true, s.setEmitterList(v)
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
	}
	return false, nil
}

// insert adds em at index at and selects it.
func (s *State) insert(at int, em Emitter) error {
	if len(s.Ems) >= fxfile.MaxEmitters {
		return fmt.Errorf("fx: an effect holds at most %d emitters", fxfile.MaxEmitters)
	}
	ems := slices.Insert(slices.Clone(s.Ems), at, em)
	ids := slices.Insert(s.itemIDs(), at, s.newIDs(1)...)
	return s.setList(ems, ids, at, slices.Insert(s.paddedPlay(), at, Playback{}))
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
	ids := slices.Delete(s.itemIDs(), i, i+1)
	return s.setList(ems, ids, min(sel, len(ems)-1), slices.Delete(s.paddedPlay(), i, i+1))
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
	vis, oldIDs := s.paddedPlay(), s.itemIDs()
	ems, ids, nplay, sel := make([]Emitter, len(order)), make([]string, len(order)), make([]Playback, len(order)), 0
	for n, o := range order {
		ems[n], ids[n], nplay[n] = s.Ems[o], oldIDs[o], vis[o]
		if o == s.Sel {
			sel = n
		}
	}
	return s.setList(ems, ids, sel, nplay)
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

func (s *State) emittersSection() toolshell.Group {
	return toolshell.Group{ID: "emitters", Label: "Emitters", Controls: []toolshell.Control{
		s.emitterList(),
		toolshell.Action(IDEmitterAdd, "Add").WithHint("Add an emitter to the effect"),
		toolshell.Action(IDEmitterReset, "Reset").WithHint("Remove all emitters and start over with one default emitter"),
	}}
}

// emitterList is the collection of the emitters in draw order: each one's
// label, image (a data URI for a built-in one), color and preview state.
func (s *State) emitterList() toolshell.Control {
	ids, thumbs := s.itemIDs(), builtinThumbs()
	solo, soloed := s.Soloed()
	items := make([]toolshell.Item, len(s.Ems))
	for i, em := range s.Ems {
		it := toolshell.Item{ID: ids[i], Label: s.emitterLabel(i), Preview: em.Sprite, Color: ColorHex(em.Color)}
		if uri, ok := thumbs[em.Sprite]; ok {
			it.Preview = uri
		}
		if s.muted(i) || soloed && i == solo {
			it.Values = map[string]json.RawMessage{}
			if s.muted(i) {
				it.Values[FieldMuted] = json.RawMessage("true")
			}
			if soloed && i == solo {
				it.Values[FieldSolo] = json.RawMessage("true")
			}
		}
		items[i] = it
	}
	sel := ""
	if len(ids) > 0 {
		sel = ids[s.Sel]
	}
	return toolshell.Collection(IDEmitterList, "Emitter", sel, items).
		WithHint("Earlier emitters draw below later ones").
		WithItemFields(
			toolshell.Boolean(FieldMuted, "Mute", false).WithHint("Leave the emitter out of the preview; not saved"),
			toolshell.Boolean(FieldSolo, "Solo", false).WithHint("Play only this emitter; not saved"),
		).
		WithItemCommands(
			toolshell.Option{ID: CommandDuplicate, Label: "Duplicate"},
			toolshell.Option{ID: CommandDelete, Label: "Delete"},
			toolshell.Option{ID: toolshell.MoveCommand, Label: "Move"},
		)
}

// emitterSection is the right section with the properties of the selected
// emitter that no other section holds: its name and draw layer.
func (s *State) emitterSection() toolshell.Group {
	return toolshell.Group{ID: "emitter", Label: "Emitter", Controls: []toolshell.Control{
		toolshell.Text(IDEmitterName, "Name", s.Em.Name),
		num(IDEmitterLayer, "Layer", float64(s.Em.Layer), 0).WithHint("Added to the component's Layer"),
	}}
}
