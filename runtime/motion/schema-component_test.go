package motion_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/motion"
)

// glowGOD names the component mtest.Glow, which no package registers: in
// these tests it is built from its schema, as an editor without the game's
// code builds it.
const glowGOD = `{"version":0,"components":[{"group":"mtest","name":"Glow","schema":{"type":"object","properties":{
"Power":{"type":"number","format":"float"},
"Range":{"type":"number","format":"double"},
"Offset":{"type":"object","properties":{"X":{"type":"number","format":"float"},"Y":{"type":"number","format":"float"}},"x-order":["X","Y"]},
"Tint":{"type":"string","format":"color"}}}}]}`

func TestTweenSchemaComponent(t *testing.T) {
	if err := god.RegisterSchemaComponents(strings.NewReader(glowGOD)); err != nil {
		t.Fatal(err)
	}
	c, ok := god.LookupComponent("mtest", "Glow")
	if !ok {
		t.Fatal("mtest.Glow is not registered")
	}
	glow, err := c.Decode(json.RawMessage(`{"Power":1,"Range":2,"Offset":{"X":1,"Y":1},"Tint":"#000000ff"}`))
	if err != nil {
		t.Fatal(err)
	}
	tint := linear("mtest.Glow.Tint", "#ff0000ff")
	tint.Relative = false
	tests := []struct {
		tween motion.Tween
		field string
		want  any
	}{
		{linear("mtest.Glow.Power", 4.0), "Power", float32(5)},
		{linear("mtest.Glow.Range", 3.0), "Range", float64(5)},
		{linear("mtest.Glow.Offset", v(2, 3)), "Offset", v(3, 4)},
		{tint, "Tint", gfx.Color(0xff0000ff)},
	}
	tw := newWorld(t)
	ents := make([]ecs.Entity, len(tests))
	for i, tt := range tests {
		ents[i] = tw.w.NewEntity(gfx.Transform{}, glow, tt.tween)
	}
	tw.step(80)
	for i, tt := range tests {
		g := reflect.ValueOf(tw.w.GetComp(ents[i], c.RuntimeID)).Elem()
		if got := g.FieldByName(tt.field).Interface(); got != tt.want {
			t.Errorf("%s = %v, want %v", tt.field, got, tt.want)
		}
	}
	if len(tw.reports) != 0 {
		t.Errorf("reports: %q", tw.reports)
	}
}
