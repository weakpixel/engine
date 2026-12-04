package script

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/goscript"
)

func TestBags(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(tTag{})
	m := te.load(t, `
func first(e) {
	e.script.Bag["hits"] = 1
	e.script.Bag["hits"]++ // the same dict before the component is added
	return e.script.Bag["hits"]
}
func read(e) { return e.script.Bag["hits"], len(e.script.Bag) }
func replace(e) { e.script.Bag = dict{"k": "v"} }
func shared() {
	world.script.Bag["quest"] = 2
	return world.script.Bag["quest"]
}
func setShared() { world.script.Bag = dict{"n": 1} }
func badSet(e) { e.script.Bag = 3 }
`)
	res, err := te.call(t, m, "first", te.entity(e))
	if err != nil || format(res) != "2" {
		t.Fatalf("first = %s, %v", format(res), err)
	}
	b := ecs.GetCompOrNil[Bag](te.w, e)
	if b == nil || b.Dict() == nil || b.Dict().Len() != 1 {
		t.Fatalf("bag after the stage = %+v", b)
	}
	if res, _ := te.call(t, m, "read", te.entity(e)); format(res) != "2 1" {
		t.Fatalf("read = %s", format(res))
	}
	if _, err := te.call(t, m, "replace", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	if v, _ := ecs.GetCompOrNil[Bag](te.w, e).Dict().Get(goscript.String("k")); v.String() != "v" {
		t.Fatalf("replaced bag holds k = %v", v)
	}
	// Assigning a dict to an entity without a bag adds it.
	e2 := te.w.NewEntity(tTag{})
	if _, err := te.call(t, m, "replace", te.entity(e2)); err != nil || !ecs.HasComp[Bag](te.w, e2) {
		t.Fatalf("assigning a bag: %v, has %v", err, ecs.HasComp[Bag](te.w, e2))
	}

	if res, err := te.call(t, m, "shared"); err != nil || format(res) != "2" {
		t.Fatalf("shared = %s, %v", format(res), err)
	}
	if _, err := te.call(t, m, "setShared"); err != nil {
		t.Fatal(err)
	}
	if v, _ := ecs.GetResourceOrNil[Bag](te.w).Dict().Get(goscript.String("n")); v.String() != "1" {
		t.Fatalf("shared bag after assign: n = %v", v)
	}
	if _, err := te.call(t, m, "badSet", te.entity(e)); err == nil || !strings.Contains(err.Error(), "cannot assign int to script.Bag: want a dict") {
		t.Fatalf("badSet: %v", err)
	}
	te.w.DeleteEntity(e)
	if _, err := te.call(t, m, "read", te.entity(e)); err == nil || !strings.Contains(err.Error(), "stale entity") {
		t.Fatalf("read on a dead entity: %v", err)
	}
}

func TestBagJSON(t *testing.T) {
	src := `{"b":[1,2.5,"x",true,null],"a":{"n":-3}}`
	var b Bag
	if err := json.Unmarshal([]byte(src), &b); err != nil {
		t.Fatal(err)
	}
	if v, _ := b.Dict().Get(goscript.String("b")); v.String() != `[1 2.5 x true nil]` {
		t.Errorf("b = %s", v)
	}
	out, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"a":{"n":-3},"b":[1,2.5,"x",true,null]}` {
		t.Errorf("round trip = %s", out)
	}
	if out, _ := json.Marshal(Bag{}); string(out) != "{}" {
		t.Errorf("zero bag = %s", out)
	}
	if err := json.Unmarshal([]byte(`null`), &b); err != nil || b.Dict() == nil || b.Dict().Len() != 0 {
		t.Errorf("null: %v, %v", err, b.Dict())
	}

	for _, tc := range []struct{ name, src, want string }{
		{"not an object", `[1]`, "a bag must be a JSON object"},
		{"bad json", `{`, "unexpected end"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := json.Unmarshal([]byte(tc.src), &b); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}

	d := goscript.NewDict()
	inner := goscript.NewDict()
	inner.Set(goscript.String("f"), (&goscript.Func{}).Value())
	d.Set(goscript.String("brain"), inner.Value())
	if _, err := json.Marshal(NewBag(d)); err == nil || !strings.Contains(err.Error(), "bag.brain.f: a func is not plain data") {
		t.Errorf("func value: %v", err)
	}
	d2 := goscript.NewDict()
	d2.Set(goscript.Int(1), goscript.Int(2))
	if _, err := json.Marshal(NewBag(d2)); err == nil || !strings.Contains(err.Error(), "key 1 is not a string") {
		t.Errorf("int key: %v", err)
	}
}

func TestBagGOD(t *testing.T) {
	c, ok := god.LookupComponent("script", "Bag")
	if !ok {
		t.Fatal("script:Bag is not registered")
	}
	v, err := c.Decode(json.RawMessage(`{"hits":0}`))
	if err != nil {
		t.Fatal(err)
	}
	b, ok := v.(*Bag)
	if !ok {
		b2, ok2 := v.(Bag)
		if !ok2 {
			t.Fatalf("decoded %T", v)
		}
		b = &b2
	}
	if n, _ := b.Dict().Get(goscript.String("hits")); n.String() != "0" {
		t.Fatalf("hits = %v", n)
	}
}

// A bag in a document holds entities as object ids; scripts read them as
// entities, and saving writes the ids back.
func TestBagEntities(t *testing.T) {
	te := newTestEngine(t, nil)
	boss := te.w.NewEntity(tHealth{HP: 9})
	refs := god.ObjectRefs([]god.Object{{ID: "boss", Entity: boss}})
	rc, _ := god.LookupComponent("script", "Bag")
	c := god.Component{Group: rc.Group, Name: rc.Name, RuntimeID: rc.RuntimeID, Schema: rc.Schema, Decode: rc.Decode}
	if !c.Schema.XEntityRefs {
		t.Fatal("script:Bag has no x-entity-refs")
	}
	v, err := god.DecodeComponent(te.w, c, json.RawMessage(`{"boss":{"$entity":"boss"},"none":{"$entity":null},"list":[{"$entity":"boss"}]}`), refs)
	if err != nil {
		t.Fatal(err)
	}
	e := te.w.NewEntity(v.(Bag))
	m := te.load(t, `
func read(e) {
	b := e.script.Bag
	return b["boss"].test.Health.HP, b["none"] == nil, b["list"][0] == b["boss"]
}
func swap(e, other) { e.script.Bag["boss"] = other }
`)
	res, err := te.call(t, m, "read", te.entity(e))
	if err != nil || format(res) != "9 true true" {
		t.Fatalf("read = %s, %v", format(res), err)
	}
	out, err := god.EncodeComponent(te.w, c, *ecs.GetCompOrNil[Bag](te.w, e), refs)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"boss":{"$entity":"boss"},"list":[{"$entity":"boss"}],"none":null}` {
		t.Fatalf("encoded %s", out)
	}
	// An entity outside the document cannot be saved by id.
	other := te.w.NewEntity(tTag{})
	if _, err := te.call(t, m, "swap", te.entity(e), te.entity(other)); err != nil {
		t.Fatal(err)
	}
	if _, err := god.EncodeComponent(te.w, c, *ecs.GetCompOrNil[Bag](te.w, e), refs); err == nil {
		t.Fatal("an entity outside the document was saved")
	}
	// Bad entity JSON.
	var b Bag
	if err := json.Unmarshal([]byte(`{"x":{"$entity":"boss"}}`), &b); err == nil || !strings.Contains(err.Error(), "a bag entity must be") {
		t.Fatalf("an id outside a document: %v", err)
	}
}
