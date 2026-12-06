package fxedit

import (
	"maps"
	"slices"
	"strings"
	"testing"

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
	r.set(t, IDEmitterDup, nil)
	if got := names(t, r); got != "a,b,b" || r.Sel != 2 {
		t.Fatalf("after duplicate: %q sel %d", got, r.Sel)
	}
	r.set(t, IDEmitterName, "c")
	r.set(t, IDEmitterUp, nil)
	if got := names(t, r); got != "a,c,b" || r.Sel != 1 {
		t.Fatalf("after move up: %q sel %d", got, r.Sel)
	}
	r.set(t, IDEmitterSel, 0)
	r.set(t, IDEmitterUp, nil) // already first: no edit
	n := len(r.edits)
	r.set(t, IDEmitterUp, nil)
	if len(r.edits) != n || r.Em.Name != "a" {
		t.Fatalf("moving the first emitter up edited the document")
	}
	r.set(t, IDEmitterDel, nil)
	if got := names(t, r); got != "c,b" || r.Sel != 0 || r.Em.Name != "c" {
		t.Fatalf("after delete: %q sel %d", got, r.Sel)
	}
	r.set(t, IDEmitterSel, 1)
	r.set(t, IDEmitterRate(), 12.0)
	if spec, _ := fxfile.Decode(r.text); spec.Emitters[1].Rate != 12 || spec.Emitters[0].Rate == 12 {
		t.Fatalf("a field edit hit the wrong emitter: %+v", spec.Emitters)
	}
	p := panel(t, r)
	if f, ok := p.Find(IDEmitterSel); !ok || len(f.Options) != 2 {
		t.Fatalf("emitter dropdown = %+v", f)
	}
}

func IDEmitterRate() string { return IDRate }

func TestEmitterLimits(t *testing.T) {
	r := untitled(t)
	if err := r.set(t, IDEmitterDel, nil); err == nil {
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
	if err := r.set(t, IDEmitterSel, 99); err == nil {
		t.Error("selected an emitter that does not exist")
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
	r.set(t, IDEmitterMute, true)
	if len(r.edits) != edits || r.Rev == rev {
		t.Fatalf("mute edited the document (%d edits) or left the preview alone (rev %d)", len(r.edits)-edits, r.Rev)
	}
	if got := preview(t, r); got != "a,b" {
		t.Fatalf("preview with c muted = %q", got)
	}
	r.set(t, IDEmitterSel, 0)
	r.set(t, IDEmitterSolo, nil)
	if got := preview(t, r); got != "a" {
		t.Fatalf("solo a = %q", got)
	}
	r.set(t, IDEmitterSolo, nil) // a is soloed: this ends the solo
	if got := preview(t, r); got != "a,b" {
		t.Fatalf("after the solo ends = %q, want the mutes back", got)
	}
	for i := range 3 {
		r.set(t, IDEmitterShow, map[string]any{"row": i, "on": false})
	}
	if got := preview(t, r); got != "" {
		t.Fatalf("everything muted = %q, want one unnamed emitter that spawns nothing", got)
	}
	if got := names(t, r); got != "a,b,c" || len(r.edits) != edits {
		t.Fatalf("saved document = %q after %d edits, mutes must not reach it", got, len(r.edits)-edits)
	}
}

func TestRowActions(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		value   any
		doc     string // emitter names after the set
		play    string // emitter names the preview plays
		sel     string // name of the selected emitter
		wantErr string
	}{
		{"show off", IDEmitterShow, map[string]any{"row": 1, "on": false}, "a,b,c", "a,c", "c", ""},
		{"solo a row", IDEmitterSoloRow, map[string]any{"row": 0, "on": true}, "a,b,c", "a", "c", ""},
		{"solo a muted row", IDEmitterSoloRow, map[string]any{"row": 1, "on": true}, "a,b,c", "b", "c", ""},
		{"duplicate a row", IDEmitterDupRow, map[string]any{"row": 0}, "a,a,b,c", "a,a,b,c", "a", ""},
		{"delete a row before the selection", IDEmitterDelRow, map[string]any{"row": 0}, "b,c", "b,c", "c", ""},
		{"delete the selected row", IDEmitterDelRow, map[string]any{"row": 2}, "a,b", "a,b", "b", ""},
		{"move to the front", IDEmitterMove, [2]int{0, 2}, "b,c,a", "b,c,a", "c", ""},
		{"move to the back", IDEmitterMove, [2]int{2, 0}, "c,a,b", "c,a,b", "c", ""},
		{"move onto itself", IDEmitterMove, [2]int{1, 1}, "a,b,c", "a,b,c", "c", ""},
		{"move out of range", IDEmitterMove, [2]int{0, 3}, "a,b,c", "a,b,c", "c", "cannot move emitter 0 to 3"},
		{"no such row", IDEmitterDelRow, map[string]any{"row": 5}, "a,b,c", "a,b,c", "c", "no emitter 5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := three(t)
			err := r.set(t, tt.id, tt.value)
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
	r.set(t, IDEmitterShow, map[string]any{"row": 0, "on": false})
	r.set(t, IDEmitterMove, [2]int{0, 2})
	if got := preview(t, r); got != "b,c" {
		t.Fatalf("after moving muted a to the front = %q", got)
	}
	r.set(t, IDEmitterSoloRow, map[string]any{"row": 1, "on": true}) // c
	r.set(t, IDEmitterDelRow, map[string]any{"row": 0})              // b
	if got := preview(t, r); got != "c" {
		t.Fatalf("after deleting b = %q, want c still soloed", got)
	}
	r.set(t, IDEmitterSoloRow, map[string]any{"row": 1, "on": true}) // a moves the solo
	if got := preview(t, r); got != "a" {
		t.Fatalf("solo moved to a = %q", got)
	}
	p := panel(t, r)
	f, _ := p.Find(IDEmitterSel)
	if len(f.Rows) != 2 || f.Rows[0].Solo || !f.Rows[1].Solo || !f.Rows[1].Hidden || f.Rows[0].Image == "" || f.Rows[0].Tint == "" {
		t.Fatalf("rows = %+v", f.Rows)
	}
	if f.Thumbs[f.Rows[0].Image] == "" || len(f.Thumbs) != 1 {
		t.Errorf("thumbnails for %v, want only the built-in %s", slices.Collect(maps.Keys(f.Thumbs)), f.Rows[0].Image)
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
	r.set(t, IDEmitterMute, true)
	r.set(t, IDEmitterSel, 1)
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
