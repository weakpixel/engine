package god

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
)

// testMover has a defaulted field, a nested struct with a defaulted leaf and
// runtime state that AfterDecode derives from authored data.
type testMover struct {
	Speed float64
	Scale struct{ X, Y float64 }
	Hits  int
	Start float64 `json:"-"`
}

func (m *testMover) AfterDecode() { m.Start = m.Speed }

var testMoverID = ecs.RegisterComp[testMover]()

func moverComponent() Component {
	return Component{
		Group: "t", Name: "Mover", RuntimeID: testMoverID, Decode: DecodeFunc[testMover](),
		Schema: MustParseSchema(`{"type":"object","properties":{
			"Speed":{"type":"number","default":1.5},
			"Scale":{"type":"object","properties":{"X":{"type":"number","default":1},"Y":{"type":"number","default":1}}},
			"Hits":{"type":"integer"}}}`),
	}
}

// TestDecodeFillsDefaults: a field a file leaves out takes its default, or
// zero without one; a complete old-style value decodes as before; unknown
// properties still fail.
func TestDecodeFillsDefaults(t *testing.T) {
	w := ecs.NewWorld()
	c := moverComponent()
	for _, tc := range []struct {
		name, raw     string
		speed, sx, sy float64
		hits          int
	}{
		{"empty", `{}`, 1.5, 1, 1, 0},
		{"partial nested", `{"Scale":{"X":2}}`, 1.5, 2, 1, 0},
		{"zero is kept", `{"Speed":0,"Hits":3}`, 0, 1, 1, 3},
		{"complete", `{"Speed":2,"Scale":{"X":3,"Y":4},"Hits":1}`, 2, 3, 4, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, err := DecodeComponent(w, c, json.RawMessage(tc.raw), nil)
			if err != nil {
				t.Fatal(err)
			}
			m := v.(testMover)
			if m.Speed != tc.speed || m.Scale.X != tc.sx || m.Scale.Y != tc.sy || m.Hits != tc.hits {
				t.Errorf("decoded %+v", m)
			}
			if m.Start != m.Speed {
				t.Errorf("AfterDecode not run: Start %v, Speed %v", m.Start, m.Speed)
			}
		})
	}
	_, err := DecodeComponent(w, c, json.RawMessage(`{"Sped":2}`), nil)
	if err == nil || !strings.Contains(err.Error(), `unknown property "Sped"`) {
		t.Errorf("typo: got %v", err)
	}
}

// TestDiffFilledKeepsOverrideToDefault: an instance that sets a field back
// to its default, over a prefab that changes it, keeps that override; a
// field both leave out is no difference.
func TestDiffFilledKeepsOverrideToDefault(t *testing.T) {
	s := moverComponent().Schema
	for _, tc := range []struct{ name, base, value, want string }{
		{"back to default", `{"Speed":3}`, `{}`, `{"Speed":1.5}`},
		{"both left out", `{}`, `{"Speed":1.5}`, ``},
		{"nested leaf", `{"Scale":{"X":2}}`, `{"Scale":{"X":2,"Y":5}}`, `{"Scale":{"Y":5}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, changed, err := diffFilled(s, json.RawMessage(tc.base), json.RawMessage(tc.value))
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if changed {
					t.Errorf("got %s, want no difference", d)
				}
				return
			}
			if eq, _ := jsonEqual(d, json.RawMessage(tc.want)); !changed || !eq {
				t.Errorf("got %s (changed %v), want %s", d, changed, tc.want)
			}
		})
	}
}

// TestSerializePrunes: Serialize writes only what differs from the defaults.
func TestSerializePrunes(t *testing.T) {
	RegisterSchema(Schema{SchemaMeta: SchemaMeta{Group: "dflt", Class: "Unit"}, Components: []Component{moverComponent()}})
	w := ecs.NewWorld()
	m := testMover{Speed: 1.5, Hits: 2}
	m.Scale.X, m.Scale.Y = 1, 3
	e := w.NewEntity(mustClassTag(SchemaMeta{Group: "dflt", Class: "Unit"}), m)
	var b strings.Builder
	if err := Serialize(w, &b, Object{SchemaMeta: SchemaMeta{Group: "dflt", Class: "Unit"}, Entity: e}); err != nil {
		t.Fatal(err)
	}
	want := `{"objects":[{"group":"dflt","class":"Unit","components":{"t:Mover":{"Hits":2,"Scale":{"Y":3}}}}]}`
	if eq, _ := jsonEqual(json.RawMessage(b.String()), json.RawMessage(want)); !eq {
		t.Errorf("Serialize =\n%s\nwant\n%s", b.String(), want)
	}
}
