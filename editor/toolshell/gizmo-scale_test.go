package toolshell

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// TestGizmoScale: view.gizmo-scale sets the tool's gizmo scale,
// clamped to 1 to 3, and GizmoPx grows with it; the shell advertises the
// capability and shows the value in its view group.
func TestGizmoScale(t *testing.T) {
	f := newFixture(t, Config{})
	f.tick(time.Millisecond)
	if !slices.Contains(f.s.Capabilities(), CapViewGizmoScale) {
		t.Fatalf("capabilities %v lack %s", f.s.Capabilities(), CapViewGizmoScale)
	}
	if got := f.s.GizmoScale(); got != 1 {
		t.Fatalf("default GizmoScale = %v, want 1", got)
	}
	old := DeviceScale
	DeviceScale = func() float64 { return 2 }
	t.Cleanup(func() { DeviceScale = old })
	for _, c := range []struct {
		set, want float32
	}{{2, 2}, {3, 3}, {9, 3}, {0, 1}, {1, 1}} {
		raw, _ := json.Marshal(c.set)
		if ok, err := f.s.SetView(IDViewGizmoScale, raw); !ok || err != nil {
			t.Fatalf("SetView(%v) = %v, %v", c.set, ok, err)
		}
		if got := f.s.GizmoScale(); got != c.want {
			t.Errorf("set %v: GizmoScale = %v, want %v", c.set, got, c.want)
		}
		if got := f.s.GizmoPx(); got != 2*c.want {
			t.Errorf("set %v: GizmoPx = %v, want %v", c.set, got, 2*c.want)
		}
	}
	if _, err := f.s.SetView(IDViewGizmoScale, json.RawMessage("2")); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.s.ViewGroup().Controls {
		if c.ID == IDViewGizmoScale {
			if string(c.Value) != "2" {
				t.Errorf("view.gizmo-scale value %s, want 2", c.Value)
			}
			return
		}
	}
	t.Fatal("no view.gizmo-scale in the view group")
}
