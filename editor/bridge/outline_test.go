package bridge

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestObjectsMessageOutline: in a room view the objects message carries
// each object's layer, parent and sorted component keys; the fields of an
// object without them are left out.
func TestObjectsMessageOutline(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	cape := strings.Replace(worldRecord("cape", "actors", 0, 0), `"Hidden":false}}}`,
		`"Hidden":false},"Parent":{"Entity":"hero","Local":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":0,"LayerMode":0,"YSortSide":0}}}}`, 1)
	f.recv(textMsg("open", "w.world.json#start", bridgeWorld(`{"x":0,"y":0}`, worldRecord("hero", "actors", 10, 0), cape)))
	if a := f.host.take("applied"); len(a) != 1 || a[0]["error"] != "" {
		t.Fatalf("applied %v", a)
	}
	objs := f.host.take("objects")
	if len(objs) == 0 {
		t.Fatal("no objects message")
	}
	got, err := json.Marshal(objs[len(objs)-1]["objects"])
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"components":["Sprite","Transform"],"id":"hero","layer":"actors"},` +
		`{"components":["Parent","Sprite","Transform"],"id":"cape","layer":"actors","parent":"hero"}]`
	if string(got) != want {
		t.Errorf("objects\n got %s\nwant %s", got, want)
	}
}
