package viewkit

import (
	"testing"

	"github.com/weakpixel/engine/editor/toolshell"
)

func TestFramesSectionAndSet(t *testing.T) {
	f := NewFrames("sheet")
	f.SetList([]Frame{{Index: 0}, {Index: 1, Name: "run"}})
	sec := f.Section()
	if sec.ID != "frames" || len(sec.Controls) != 2 {
		t.Fatalf("section = %+v", sec)
	}
	list := sec.Controls[1]
	if list.ID != "sheet.frame" || list.Kind != toolshell.KindCollection || len(list.Items) != 2 ||
		list.Items[1].ID != "1" || list.Items[1].Label != "1 run" || string(list.Value) != `""` {
		t.Errorf("list = %+v", list)
	}
	if err := (toolshell.State{Groups: []toolshell.Group{sec}}).Check(); err != nil {
		t.Errorf("Check: %v", err)
	}
	for _, c := range []struct {
		id, val string
		sel     int
		mode    LabelMode
		ok, err bool
	}{
		{"sheet.frame", `"1"`, 1, LabelBoth, true, false},
		{"sheet.frame", `"1"`, 1, LabelBoth, true, false}, // again: still selected
		{"sheet.frame", `"2"`, 1, LabelBoth, true, true},
		{"sheet.frame", `"01"`, 1, LabelBoth, true, true},
		{"sheet.frame", "1", 1, LabelBoth, true, true},
		{"sheet.labels", "3", 1, LabelNone, true, false},
		{"sheet.labels", "4", 1, LabelNone, true, true},
		{"sheet.frame", `""`, -1, LabelNone, true, false},
		{"atlas.frame", `"1"`, -1, LabelNone, false, false},
	} {
		ok, err := f.Set(c.id, []byte(c.val))
		if ok != c.ok || (err != nil) != c.err || f.Sel != c.sel || f.Mode != c.mode {
			t.Errorf("Set(%s, %s) = %v, %v; sel %d mode %d", c.id, c.val, ok, err, f.Sel, f.Mode)
		}
	}
	f.Sel = 1
	f.SetList([]Frame{{Index: 0}})
	if f.Sel != -1 {
		t.Errorf("a selection past the new list was kept: %d", f.Sel)
	}
}
