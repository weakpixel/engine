package fxedit

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/particles/fxfile"
)

// names returns the emitter names of the last written document.
func names(t *testing.T, r *rig) string {
	t.Helper()
	spec, err := fxfile.Decode(r.text)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range spec.Emitters {
		out = append(out, e.Name)
	}
	return strings.Join(out, ",")
}

func TestEmitterList(t *testing.T) {
	r := untitled(t)
	r.set(t, IDEmitterName, "a")
	r.set(t, IDEmitterAdd, nil)
	r.set(t, IDEmitterName, "b")
	if got := names(t, r); got != "a,b" || r.Sel != 1 || r.Em.Name != "b" {
		t.Fatalf("after add: %q sel %d em %q", got, r.Sel, r.Em.Name)
	}
	r.command(t, CommandDuplicate, 1, 0)
	if got := names(t, r); got != "a,b,b" || r.Sel != 2 {
		t.Fatalf("after duplicate: %q sel %d", got, r.Sel)
	}
	r.set(t, IDEmitterName, "c")
	r.command(t, toolshell.MoveCommand, 2, 1)
	if got := names(t, r); got != "a,c,b" || r.Sel != 1 {
		t.Fatalf("after move up: %q sel %d", got, r.Sel)
	}
	r.pick(t, 0)
	n := len(r.edits)
	r.command(t, toolshell.MoveCommand, 0, 0) // onto itself: no edit
	if len(r.edits) != n || r.Em.Name != "a" {
		t.Fatalf("moving the first emitter onto itself edited the document")
	}
	r.command(t, CommandDelete, 0, 0)
	if got := names(t, r); got != "c,b" || r.Sel != 0 || r.Em.Name != "c" {
		t.Fatalf("after delete: %q sel %d", got, r.Sel)
	}
	r.pick(t, 1)
	r.set(t, IDRate, 12.0)
	if spec, _ := fxfile.Decode(r.text); spec.Emitters[1].Rate != 12 || spec.Emitters[0].Rate == 12 {
		t.Fatalf("a field edit hit the wrong emitter: %+v", spec.Emitters)
	}
	p := panel(t, r)
	if f, ok := p.Find(IDEmitterList); !ok || len(f.Items) != 2 || f.Kind != toolshell.KindCollection {
		t.Fatalf("emitter list = %+v", f)
	}
}

// Item IDs stay with their emitter: a command sent for an ID still hits it
// after a reorder.
func TestEmitterItemIDsAreStable(t *testing.T) {
	r := three(t)
	ids := r.ids()
	r.command(t, toolshell.MoveCommand, 0, 2) // a to the back: b, c, a
	if got := r.ids(); !slices.Equal(got, []string{ids[1], ids[2], ids[0]}) {
		t.Fatalf("ids after move = %v, want %v reordered", got, ids)
	}
	if err := r.set(t, IDEmitterList+"."+CommandDelete, toolshell.ItemArgs{Item: ids[0]}); err != nil {
		t.Fatal(err)
	}
	if got := names(t, r); got != "b,c" {
		t.Fatalf("deleting a by its id left %q", got)
	}
	r.set(t, IDEmitterAdd, nil)
	if got := r.ids(); slices.Contains(ids, got[2]) {
		t.Errorf("a new emitter reused id %q", got[2])
	}
}

func TestEmitterLimits(t *testing.T) {
	r := untitled(t)
	if err := r.command(t, CommandDelete, 0, 0); err == nil {
		t.Error("deleted the only emitter")
	}
	for range fxfile.MaxEmitters - 1 {
		if err := r.set(t, IDEmitterAdd, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.set(t, IDEmitterAdd, nil); err == nil || len(r.Ems) != fxfile.MaxEmitters {
		t.Errorf("added a ninth emitter: err=%v len=%d", err, len(r.Ems))
	}
	if err := r.set(t, IDEmitterList, "e99"); err == nil {
		t.Error("selected an emitter that does not exist")
	}
	sel := r.Sel
	if err := r.set(t, IDEmitterList, ""); err != nil || r.Sel != sel {
		t.Errorf("selecting none = %v, sel %d; want the selection kept", err, r.Sel)
	}
}

// preview returns the emitter names the preview plays.
func preview(t *testing.T, r *rig) string {
	t.Helper()
	spec, err := fxfile.Decode(r.previewText())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range spec.Emitters {
		out = append(out, e.Name)
	}
	return strings.Join(out, ",")
}

// three returns an untitled effect with the emitters a, b and c, c selected.
func three(t *testing.T) *rig {
	t.Helper()
	r := untitled(t)
	r.set(t, IDEmitterName, "a")
	for _, n := range []string{"b", "c"} {
		r.set(t, IDEmitterAdd, nil)
		r.set(t, IDEmitterName, n)
	}
	return r
}

func TestMuteAndSoloArePreviewOnly(t *testing.T) {
	r := three(t)
	edits, rev := len(r.edits), r.Rev
	r.item(t, 2, FieldMuted, true)
	if len(r.edits) != edits || r.Rev == rev {
		t.Fatalf("mute edited the document (%d edits) or left the preview alone (rev %d)", len(r.edits)-edits, r.Rev)
	}
	if got := preview(t, r); got != "a,b" {
		t.Fatalf("preview with c muted = %q", got)
	}
	r.item(t, 0, FieldSolo, true)
	if got := preview(t, r); got != "a" {
		t.Fatalf("solo a = %q", got)
	}
	r.item(t, 0, FieldSolo, false)
	if got := preview(t, r); got != "a,b" {
		t.Fatalf("after the solo ends = %q, want the mutes back", got)
	}
	for i := range 3 {
		r.item(t, i, FieldMuted, true)
	}
	if got := preview(t, r); got != "" {
		t.Fatalf("everything muted = %q, want one unnamed emitter that spawns nothing", got)
	}
	if got := names(t, r); got != "a,b,c" || len(r.edits) != edits {
		t.Fatalf("saved document = %q after %d edits, mutes must not reach it", got, len(r.edits)-edits)
	}
}

func TestItemActions(t *testing.T) {
	tests := []struct {
		name    string
		do      func(t *testing.T, r *rig) error
		doc     string // emitter names after the change
		play    string // emitter names the preview plays
		sel     string // name of the selected emitter
		wantErr string
	}{
		{"mute", func(t *testing.T, r *rig) error { return r.item(t, 1, FieldMuted, true) }, "a,b,c", "a,c", "c", ""},
		{"solo", func(t *testing.T, r *rig) error { return r.item(t, 0, FieldSolo, true) }, "a,b,c", "a", "c", ""},
		{"duplicate", func(t *testing.T, r *rig) error { return r.command(t, CommandDuplicate, 0, 0) }, "a,a,b,c", "a,a,b,c", "a", ""},
		{"delete before the selection", func(t *testing.T, r *rig) error { return r.command(t, CommandDelete, 0, 0) }, "b,c", "b,c", "c", ""},
		{"delete the selected", func(t *testing.T, r *rig) error { return r.command(t, CommandDelete, 2, 0) }, "a,b", "a,b", "b", ""},
		{"move to the back", func(t *testing.T, r *rig) error { return r.command(t, toolshell.MoveCommand, 0, 2) }, "b,c,a", "b,c,a", "c", ""},
		{"move to the front", func(t *testing.T, r *rig) error { return r.command(t, toolshell.MoveCommand, 2, 0) }, "c,a,b", "c,a,b", "c", ""},
		{"move out of range", func(t *testing.T, r *rig) error { return r.command(t, toolshell.MoveCommand, 0, 3) }, "a,b,c", "a,b,c", "c", "cannot move emitter 0 to 3"},
		{"no such item", func(t *testing.T, r *rig) error {
			return r.set(t, IDEmitterList+"."+CommandDelete, toolshell.ItemArgs{Item: "nope"})
		}, "a,b,c", "a,b,c", "c", `no emitter "nope"`},
		{"unknown item field", func(t *testing.T, r *rig) error { return r.item(t, 0, "hidden", true) }, "a,b,c", "a,b,c", "c", `no field "hidden"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := three(t)
			err := tt.do(t, r)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if got := names(t, r); got != tt.doc {
				t.Errorf("document = %q, want %q", got, tt.doc)
			}
			if got := preview(t, r); got != tt.play {
				t.Errorf("preview = %q, want %q", got, tt.play)
			}
			if r.Em.Name != tt.sel || r.Ems[r.Sel].Name != tt.sel {
				t.Errorf("selected %q, want %q", r.Em.Name, tt.sel)
			}
		})
	}
}

// Mutes and the solo stay with their emitter when the list changes.
func TestPlaybackFollowsTheEmitter(t *testing.T) {
	r := three(t)
	r.item(t, 0, FieldMuted, true)
	r.command(t, toolshell.MoveCommand, 0, 2) // b, c, a
	if got := preview(t, r); got != "b,c" {
		t.Fatalf("after moving muted a to the back = %q", got)
	}
	r.item(t, 1, FieldSolo, true)     // c
	r.command(t, CommandDelete, 0, 0) // b
	if got := preview(t, r); got != "c" {
		t.Fatalf("after deleting b = %q, want c still soloed", got)
	}
	r.item(t, 1, FieldSolo, true) // a moves the solo
	if got := preview(t, r); got != "a" {
		t.Fatalf("solo moved to a = %q", got)
	}
	p := panel(t, r)
	f, _ := p.Find(IDEmitterList)
	if len(f.Items) != 2 {
		t.Fatalf("items = %+v", f.Items)
	}
	c, a := f.Items[0], f.Items[1]
	if string(c.Values[FieldSolo]) == "true" || string(a.Values[FieldSolo]) != "true" || string(a.Values[FieldMuted]) != "true" {
		t.Errorf("item values = %v, %v; want a muted and soloed", c.Values, a.Values)
	}
	if !strings.HasPrefix(c.Preview, "data:image/png;base64,") || c.Color == "" {
		t.Errorf("item c preview %.30q color %q; want the built-in sprite's data URI and the color", c.Preview, c.Color)
	}
}

func TestSaveCopiesEveryBuiltinSprite(t *testing.T) {
	r := untitled(t)
	r.set(t, IDEmitterAdd, nil)
	other := BuiltinKeys()[len(BuiltinKeys())-1]
	next := r.Em
	next.Sprite = other
	if err := r.setEmitter(next); err != nil {
		t.Fatal(err)
	}
	if err := r.set(t, SaveGoID, nil); err != nil {
		t.Fatal(err)
	}
	spec, err := fxfile.Decode(r.text)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.files) != 2 || spec.Emitters[0].Sprite != "global/fx/smoke.png" || spec.Emitters[1].Sprite != "global/fx/smoke-2.png" {
		t.Fatalf("files %v, sprites %q %q", fileKeys(r.files), spec.Emitters[0].Sprite, spec.Emitters[1].Sprite)
	}
}

func TestResetEmitters(t *testing.T) {
	r := untitled(t)
	r.set(t, IDEmitterAdd, nil)
	r.set(t, IDEmitterAdd, nil)
	r.item(t, 2, FieldMuted, true)
	r.pick(t, 1)
	if err := r.set(t, IDEmitterReset, nil); err != nil {
		t.Fatal(err)
	}
	if len(r.Ems) != 1 || r.Ems[0] != Presets()[DefaultPreset].Emitters[0] || r.Sel != 0 || r.muted(0) {
		t.Fatalf("after reset: %d emitters sel=%d muted=%v", len(r.Ems), r.Sel, r.Play)
	}
	if spec, err := fxfile.Decode(r.text); err != nil || len(spec.Emitters) != 1 {
		t.Fatalf("document after reset: %v %+v", err, spec)
	}
}
