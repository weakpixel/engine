package gfx_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/god"
)

func TestRect(t *testing.T) {
	r := gfx.Rect{Min: gfx.Vec2{X: 0, Y: 0}, Max: gfx.Vec2{X: 10, Y: 10}}
	tests := []struct {
		name string
		rect gfx.Rect
		p    gfx.Vec2
		want bool
	}{
		{"inside", r, gfx.Vec2{X: 5, Y: 5}, true},
		{"min edge is inside", r, gfx.Vec2{X: 0, Y: 0}, true},
		{"max edge is outside", r, gfx.Vec2{X: 10, Y: 5}, false},
		{"outside", r, gfx.Vec2{X: -1, Y: 5}, false},
		{"grown reaches it", r.Grow(2), gfx.Vec2{X: -1, Y: 5}, true},
		{"shrunk drops it", r.Grow(-6), gfx.Vec2{X: 5, Y: 5}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rect.Contains(tc.p); got != tc.want {
				t.Fatalf("Contains(%v) = %v, want %v", tc.p, got, tc.want)
			}
		})
	}
}

func TestVec2Lerp(t *testing.T) {
	a, b := gfx.Vec2{X: 0, Y: 10}, gfx.Vec2{X: 10, Y: 20}
	if got := a.Lerp(b, 0); got != a {
		t.Fatalf("Lerp 0 = %v", got)
	}
	if got := a.Lerp(b, 1); got != b {
		t.Fatalf("Lerp 1 = %v", got)
	}
	if got := a.Lerp(b, 0.5); got != (gfx.Vec2{X: 5, Y: 15}) {
		t.Fatalf("Lerp 0.5 = %v", got)
	}
}

func TestColorFloats(t *testing.T) {
	tests := []struct {
		name       string
		c          gfx.Color
		r, g, b, a float32
	}{
		{"zero is white", 0, 1, 1, 1, 1},
		{"white", gfx.White, 1, 1, 1, 1},
		{"black", gfx.Black, 0, 0, 0, 1},
		{"transparent", gfx.RGBA(255, 255, 255, 0), 1, 1, 1, 0},
		{"red", gfx.RGBA(255, 0, 0, 255), 1, 0, 0, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, g, b, a := tc.c.Floats()
			if r != tc.r || g != tc.g || b != tc.b || a != tc.a {
				t.Fatalf("Floats() = %v %v %v %v, want %v %v %v %v", r, g, b, a, tc.r, tc.g, tc.b, tc.a)
			}
		})
	}
}

// TestVisualGODRoundTrip checks that the components survive the Game Object
// Definition runtime, including the nested Vec2 fields.
func TestVisualGODRoundTrip(t *testing.T) {
	godJSON, err := os.ReadFile("../godspecs/gfx.god.json")
	if err != nil {
		t.Fatal(err)
	}
	world := ecs.NewWorld()
	doc := `{"objects":[{"class":"Visual","components":{` +
		`"Transform":{"Pos":{"X":1,"Y":2},"Rot":0.5,"Scale":{"X":2,"Y":2}},` +
		`"Sprite":{"Layer":3,"Origin":{"X":0.5,"Y":0.5},"FlipX":true,"FlipY":false,"Tint":"#ff0000ff","Blend":0,"Hidden":false}}}]}`

	objs, err := god.Deserialize(world, strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	got := gfx.NewVisualView(world).Get(objs[0].Entity)
	if got.Transform.Pos != (gfx.Vec2{X: 1, Y: 2}) || !got.Sprite.FlipX {
		t.Fatalf("Deserialize produced %+v %+v", got.Transform, got.Sprite)
	}

	// Handles are runtime-only: the schema lists them as asset keys, and the
	// playback state of Animator as runtime fields (see package resolver for
	// the round trip through real assets).
	for _, want := range []string{`"x-asset": "sprite"`, `"x-asset": "clip"`, `"x-runtime": true`} {
		if !strings.Contains(string(godJSON), want) {
			t.Fatalf("gfx.god.json lacks %s", want)
		}
	}

	var buf strings.Builder
	if err := god.Serialize(world, &buf, objs...); err != nil {
		t.Fatal(err)
	}
	if _, err := god.Deserialize(ecs.NewWorld(), strings.NewReader(buf.String())); err != nil {
		t.Fatalf("round trip of Serialize's own output failed: %v", err)
	}
}

// TestObjectGODRoundTrip: an Object, the base editors start from, holds
// any other component, is found by a typed view of those components, and
// keeps its class through Serialize.
func TestObjectGODRoundTrip(t *testing.T) {
	world := ecs.NewWorld()
	doc := `{"objects":[{"class":"Object","components":{"Transform":{"Pos":{"X":3,"Y":4}},"Sprite":{"Layer":2}}}]}`
	objs, err := god.Deserialize(world, strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := god.LookupSchema("", "Object"); !ok || !s.Base {
		t.Fatalf("Object schema = %+v, %v; want a base", s, ok)
	}
	if got := gfx.NewVisualView(world).Get(objs[0].Entity); got.Sprite == nil || got.Sprite.Layer != 2 {
		t.Fatalf("the Visual view does not see the Object's sprite: %+v", got)
	}
	var buf strings.Builder
	if err := god.Serialize(world, &buf, objs...); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); !strings.Contains(out, `"class":"Object"`) || !strings.Contains(out, `"Sprite"`) {
		t.Fatalf("Serialize = %s", out)
	}
}

func TestParticlesSchema(t *testing.T) {
	godJSON, err := os.ReadFile("../godspecs/gfx.god.json")
	if err != nil {
		t.Fatal(err)
	}
	var god struct {
		Components []struct {
			Group, Name string
			Schema      struct {
				Properties map[string]map[string]any
			}
		}
	}
	if err := json.Unmarshal(godJSON, &god); err != nil {
		t.Fatal(err)
	}
	var props map[string]map[string]any
	for _, c := range god.Components {
		if c.Group == "" && c.Name == "ParticleEmitter" {
			props = c.Schema.Properties
		}
	}
	if props == nil {
		t.Fatal("ParticleEmitter is not in gfx.god.json")
	}
	for _, f := range []string{"Pool", "Time", "Live", "Done"} {
		if props[f]["x-runtime"] != true {
			t.Errorf("%s is not x-runtime: %v", f, props[f])
		}
	}
	for _, f := range []string{"Effect", "Layer", "Stop", "Seed"} {
		if props[f]["x-runtime"] != nil {
			t.Errorf("%s must be authored data", f)
		}
	}
	if props["Effect"]["x-asset"] != "effect" {
		t.Errorf("Effect x-asset = %v, want effect", props["Effect"]["x-asset"])
	}
	// Every other property overrides an effect value: Sprite and Shader
	// by handle, the rest as nullable (nil: from the effect).
	for name, p := range props {
		switch name {
		case "Effect", "Layer", "Stop", "Seed", "Pool", "Time", "Live", "Done", "Sprite", "Shader":
		default:
			if p["nullable"] != true {
				t.Errorf("override %s is not nullable: %v", name, p)
			}
		}
	}
	if len(props) != 37 {
		t.Errorf("ParticleEmitter has %d properties, want 8 fields, Sprite, Shader and 27 overrides", len(props))
	}
}

// TestTransformDecodeHasNoPreviousPose: Prev is runtime state, not in files,
// and a decoded Transform has none, so a level object is drawn at Pos on its
// first frame instead of being blended in from the origin.
func TestTransformDecodeHasNoPreviousPose(t *testing.T) {
	rc, ok := god.LookupComponent("", "Transform")
	if !ok {
		t.Fatal("Transform is not registered")
	}
	c := god.Component{Group: rc.Group, Name: rc.Name, RuntimeID: rc.RuntimeID, Schema: rc.Schema, Decode: rc.Decode}
	w := ecs.NewWorld()
	v, err := god.DecodeComponent(w, c, json.RawMessage(`{"Pos":{"X":4,"Y":5}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := v.(gfx.Transform)
	if tr.Prev.Set || tr.Scale != (gfx.Vec2{X: 1, Y: 1}) {
		t.Errorf("decoded %+v, want no previous pose and the default Scale", tr)
	}
	if _, err := god.DecodeComponent(w, c, json.RawMessage(`{"Prev":{"Set":true}}`), nil); err == nil ||
		!strings.Contains(err.Error(), "runtime field") {
		t.Errorf("Prev in a file: got %v, want a runtime field error", err)
	}
}

// TestTransformPose: Snapshot records the pose, Teleport drops it, and
// PrevPose falls back to the current pose when none is recorded.
func TestTransformPose(t *testing.T) {
	tr := gfx.Transform{Pos: gfx.Vec2{X: 1, Y: 2}, Rot: 0.5}
	cur := gfx.Pose{Pos: gfx.Vec2{X: 1, Y: 2}, Rot: 0.5, Set: true}
	if got := tr.PrevPose(); got != cur {
		t.Fatalf("new Transform: PrevPose %+v, want the current pose %+v", got, cur)
	}
	tr.Snapshot()
	tr.Pos, tr.Rot, tr.Scale = gfx.Vec2{X: 9}, 1, gfx.Vec2{X: 2, Y: 2}
	if got := tr.PrevPose(); got != cur {
		t.Fatalf("after Snapshot and a move: PrevPose %+v, want %+v", got, cur)
	}
	tr.Teleport(gfx.Vec2{X: -3})
	want := gfx.Pose{Pos: gfx.Vec2{X: -3}, Rot: 1, Scale: gfx.Vec2{X: 2, Y: 2}, Set: true}
	if got := tr.PrevPose(); tr.Prev.Set || tr.Pos != want.Pos || got != want {
		t.Fatalf("after Teleport: %+v, PrevPose %+v, want %+v", tr, got, want)
	}
}
