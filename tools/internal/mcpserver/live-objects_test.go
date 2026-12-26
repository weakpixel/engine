package mcpserver

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFilterObjects(t *testing.T) {
	objs := []objectInfo{
		{ID: "hero", Layer: "actors", Components: []string{"RoomTraveler", "Sprite"}},
		{ID: "Door-1", Layer: "back", Components: []string{"RoomExit"}},
		{ID: "door-2", Layer: "actors", Components: []string{"RoomExit", "Sprite"}},
	}
	tests := []struct {
		name string
		args liveObjectsArgs
		want string
	}{
		{"none", liveObjectsArgs{}, "hero,Door-1,door-2"},
		{"id, case ignored", liveObjectsArgs{ID: "DOOR"}, "Door-1,door-2"},
		{"layer", liveObjectsArgs{Layer: "actors"}, "hero,door-2"},
		{"component", liveObjectsArgs{Component: "RoomExit"}, "Door-1,door-2"},
		{"all combined", liveObjectsArgs{ID: "door", Layer: "actors", Component: "Sprite"}, "door-2"},
		{"no match", liveObjectsArgs{Component: "Label"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterObjects(objs, tt.args)
			if got == nil {
				t.Fatal("nil result")
			}
			ids := make([]string, len(got))
			for i, o := range got {
				ids[i] = o.ID
			}
			if strings.Join(ids, ",") != tt.want {
				t.Errorf("ids %v, want %s", ids, tt.want)
			}
		})
	}
}

// TestListLiveObjectsDetails: against a real bridge, list_live_objects
// returns each object's parent and components, and a filter narrows the
// list and adds total.
func TestListLiveObjectsDetails(t *testing.T) {
	dir := copyFixture(t)
	s, _, tl, err := build(Options{ProjectOptions: ProjectOptions{Dir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	p := newInproc(t)
	if err := p.cl.waitReady(context.Background(), 5*time.Second, protocolVersion); err != nil {
		t.Fatal(err)
	}
	cape := strings.Replace(visualObject("cape", 0, 0), `"Hidden":false}}}`,
		`"Hidden":false},"Parent":{"Entity":"hero","Local":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":0,"LayerMode":0,"YSortSide":0}}}}`, 1)
	if err := p.cl.apply(context.Background(), "document", "", docText(visualObject("hero", 1, 2), cape)); err != nil {
		t.Fatal(err)
	}
	attachClient(t, tl, p.cl, "global/prefabs/crate.prefab.json", false)

	live := mustCall(t, s, "list_live_objects", `{}`)
	if got := mustJSONText(live["objects"]); got != `[{"components":["Sprite","Transform"],"id":"hero"},{"components":["Parent","Sprite","Transform"],"id":"cape","parent":"hero"}]` {
		t.Errorf("objects %s", got)
	}
	if _, ok := live["total"]; ok {
		t.Error("total without a filter")
	}
	narrow := mustCall(t, s, "list_live_objects", `{"component":"Parent"}`)
	if got := mustJSONText(narrow["objects"]); !strings.Contains(got, `"id":"cape"`) || strings.Contains(got, `"id":"hero"`) || narrow["total"] != float64(2) {
		t.Errorf("component filter: objects %s, total %v", got, narrow["total"])
	}
}
