package script

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/xmath"
)

// armorGOD names the component stest.Armor, which no package registers:
// it is built from its schema, as an editor without the game's code builds
// it.
const armorGOD = `{"version":0,"components":[{"group":"stest","name":"Armor","schema":{"type":"object","properties":{
"Value":{"type":"integer","format":"int32","minimum":-2147483648,"maximum":2147483647},
"Pos":{"type":"object","properties":{"X":{"type":"number","format":"float"},"Y":{"type":"number","format":"float"}},"x-order":["X","Y"]},
"Tint":{"type":"string","format":"color"}},"x-order":["Value","Pos","Tint"]}}]}`

func TestScriptsReachSchemaComponents(t *testing.T) {
	if err := god.RegisterSchemaComponents(strings.NewReader(armorGOD)); err != nil {
		t.Fatal(err)
	}
	c, _ := god.LookupComponent("stest", "Armor")
	armor, err := c.Decode(json.RawMessage(`{"Value":2}`))
	if err != nil {
		t.Fatal(err)
	}
	te := newTestEngine(t, nil) // after the registration: the env lists the components there are
	e := te.w.NewEntity(armor)
	m := te.load(t, `
func bump(e) {
	e.stest.Armor.Value += 1
	e.stest.Armor.Pos = vec2(3, 4)
	e.stest.Armor.Tint = rgba(255, 0, 0, 255)
	return e.stest.Armor.Value
}
func spawn() { world.Spawn(comp.stest.Armor{Value: 7}) }
func sum() {
	n := 0
	for e := range world.Query(comp.stest.Armor) {
		n += e.stest.Armor.Value
	}
	return n
}
`)
	res, err := te.call(t, m, "bump", te.entity(e))
	if err != nil {
		t.Fatal(err)
	}
	if format(res) != "3" {
		t.Errorf("bump = %s, want 3", format(res))
	}
	got := reflect.ValueOf(te.w.GetComp(e, c.RuntimeID)).Elem()
	if v := got.FieldByName("Value").Interface(); v != int32(3) {
		t.Errorf("Value = %v, want 3", v)
	}
	if v := got.FieldByName("Pos").Interface(); v != (xmath.Vec2{X: 3, Y: 4}) {
		t.Errorf("Pos = %v, want (3, 4)", v)
	}
	if v := got.FieldByName("Tint").Interface(); v != gfx.RGBA(255, 0, 0, 255) {
		t.Errorf("Tint = %v, want red", v)
	}
	if _, err := te.call(t, m, "spawn"); err != nil {
		t.Fatal(err)
	}
	if res, err := te.call(t, m, "sum"); err != nil || format(res) != "10" {
		t.Errorf("sum = %s, %v; want 3 + 7", format(res), err)
	}
}
