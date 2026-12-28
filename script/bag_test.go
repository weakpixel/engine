package script

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/goscript"
)

func TestBags(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(tTag{})
	m := te.load(t, `
func first(e) {
	e.ScriptData["hits"] = 1
	e.ScriptData["hits"]++ // the same dict before the component is added
	return e.ScriptData["hits"]
}
func read(e) { return e.ScriptData["hits"], len(e.ScriptData) }
func replace(e) { e.ScriptData = dict{"k": "v"} }
func shared() {
	res.ScriptData["quest"] = 2
	return res.ScriptData["quest"]
}
func badSet(e) { e.ScriptData = 3 }
`)
	res, err := te.call(t, m, "first", te.entity(e))
	if err != nil || format(res) != "2" {
		t.Fatalf("first = %s, %v", format(res), err)
	}
	b := ecs.GetCompOrNil[Data](te.w, e)
	if b == nil || b.Dict() == nil || b.Dict().Len() != 1 {
		t.Fatalf("bag after the stage = %+v", b)
	}
	if res, _ := te.call(t, m, "read", te.entity(e)); format(res) != "2 1" {
		t.Fatalf("read = %s", format(res))
	}
	if _, err := te.call(t, m, "replace", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	if v, _ := ecs.GetCompOrNil[Data](te.w, e).Dict().Get(goscript.String("k")); v.String() != "v" {
		t.Fatalf("replaced bag holds k = %v", v)
	}
	// Assigning a dict to an entity without a bag adds it.
	e2 := te.w.NewEntity(tTag{})
	if _, err := te.call(t, m, "replace", te.entity(e2)); err != nil || !ecs.HasComp[Data](te.w, e2) {
		t.Fatalf("assigning a bag: %v, has %v", err, ecs.HasComp[Data](te.w, e2))
	}

	if res, err := te.call(t, m, "shared"); err != nil || format(res) != "2" {
		t.Fatalf("shared = %s, %v", format(res), err)
	}
	if v, _ := ecs.GetResourceOrNil[Data](te.w).Dict().Get(goscript.String("quest")); v.String() != "2" {
		t.Fatalf("shared bag: quest = %v", v)
	}
	// The shared bag is a resource: scripts change its dict, never replace it.
	if _, err := goscript.Compile("t.gs", testScript("t.gs", `func f() { res.ScriptData = dict{} }`), te.rt.Env()); err == nil || !strings.Contains(err.Error(), "cannot assign to res.ScriptData (read-only)") {
		t.Fatalf("replacing the shared bag: %v", err)
	}
	if _, err := te.call(t, m, "badSet", te.entity(e)); err == nil || !strings.Contains(err.Error(), "cannot assign int to ScriptData: want a dict") {
		t.Fatalf("badSet: %v", err)
	}
	te.w.DeleteEntity(e)
	if _, err := te.call(t, m, "read", te.entity(e)); err == nil || !strings.Contains(err.Error(), "stale entity") {
		t.Fatalf("read on a dead entity: %v", err)
	}
}

func TestBagJSON(t *testing.T) {
	src := `{"b":[1,2.5,"x",true,null],"a":{"n":-3}}`
	var b Data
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
	if out, _ := json.Marshal(Data{}); string(out) != "{}" {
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
	if _, err := json.Marshal(NewData(d)); err == nil || !strings.Contains(err.Error(), "bag.brain.f: a func is not plain data") {
		t.Errorf("func value: %v", err)
	}
	d2 := goscript.NewDict()
	d2.Set(goscript.Int(1), goscript.Int(2))
	if _, err := json.Marshal(NewData(d2)); err == nil || !strings.Contains(err.Error(), "key 1 is not a string") {
		t.Errorf("int key: %v", err)
	}
}

func TestBagGOD(t *testing.T) {
	c, ok := god.LookupComponent("", "ScriptData")
	if !ok {
		t.Fatal("ScriptData is not registered")
	}
	v, err := c.Decode(json.RawMessage(`{"hits":0}`))
	if err != nil {
		t.Fatal(err)
	}
	b, ok := v.(*Data)
	if !ok {
		b2, ok2 := v.(Data)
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
	c, _ := god.LookupComponent("", "ScriptData")
	if !c.Schema.XEntityRefs {
		t.Fatal("ScriptData has no x-entity-refs")
	}
	v, err := god.DecodeComponent(te.w, c, json.RawMessage(`{"boss":{"$entity":"boss"},"none":{"$entity":null},"list":[{"$entity":"boss"}]}`), refs)
	if err != nil {
		t.Fatal(err)
	}
	e := te.w.NewEntity(v.(Data))
	m := te.load(t, `
func read(e) {
	b := e.ScriptData
	return b["boss"].test.Health.HP, b["none"] == nil, b["list"][0] == b["boss"]
}
func swap(e, other) { e.ScriptData["boss"] = other }
`)
	res, err := te.call(t, m, "read", te.entity(e))
	if err != nil || format(res) != "9 true true" {
		t.Fatalf("read = %s, %v", format(res), err)
	}
	out, err := god.EncodeComponent(te.w, c, *ecs.GetCompOrNil[Data](te.w, e), refs)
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
	if _, err := god.EncodeComponent(te.w, c, *ecs.GetCompOrNil[Data](te.w, e), refs); err == nil {
		t.Fatal("an entity outside the document was saved")
	}
	// Bad entity JSON.
	var b Data
	if err := json.Unmarshal([]byte(`{"x":{"$entity":"boss"}}`), &b); err == nil || !strings.Contains(err.Error(), "a bag entity must be") {
		t.Fatalf("an id outside a document: %v", err)
	}
}

// TestBagDot covers dot access on both bags: reads, writes, dicts created
// on write, a bag created on first use, nested data from JSON, and maybe.
func TestBagDot(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(tTag{})
	var loaded Data
	if err := json.Unmarshal([]byte(`{"quest":{"stage":1,"name":"intro"}}`), &loaded); err != nil {
		t.Fatal(err)
	}
	withData := te.w.NewEntity(tTag{}, loaded)
	m := te.load(t, `package behavior

func Spawn(self) {
	self.ScriptData.hits = 1
	self.ScriptData.hits++ // the same dict before the component is added
	self.ScriptData.quest.stage = 2
}

func Update(self, dt) {
	self.ScriptData.quest.stage++
}

func shared() {
	res.ScriptData.quest = 2
	res.ScriptData.world.boss.alive = true
	return res.ScriptData.quest, res.ScriptData["world"]["boss"]["alive"]
}

func Enter(self, other) {
	return maybe(other.test.Health.HP), maybe(other.ScriptData.quest.missing.x), maybe(other.ScriptData.quest.name)
}
`)
	if _, err := te.call(t, m, "Spawn", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	b := ecs.GetCompOrNil[Data](te.w, e)
	if b == nil {
		t.Fatal("no bag after the stage")
	}
	if got := b.Dict().Value().String(); got != "map[hits:2 quest:map[stage:2]]" {
		t.Fatalf("bag = %s", got)
	}
	if _, err := te.call(t, m, "Update", te.entity(withData), goscript.Float(0.1)); err != nil {
		t.Fatal(err)
	}
	if got := ecs.GetCompOrNil[Data](te.w, withData).Dict().Value().String(); got != "map[quest:map[name:intro stage:2]]" {
		t.Fatalf("loaded bag = %s", got)
	}
	if res, err := te.call(t, m, "shared"); err != nil || format(res) != "2 true" {
		t.Fatalf("shared = %s, %v", format(res), err)
	}
	if res, err := te.call(t, m, "Enter", te.entity(e), te.entity(withData)); err != nil || format(res) != "nil nil intro" {
		t.Fatalf("Enter = %s, %v", format(res), err)
	}
}
