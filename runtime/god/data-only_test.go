package god

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
)

// loadDataOnlyFixture registers the pf test components and the fixture GOD
// file, which names sample.Health and sample.Tint (no package registers
// them).
func loadDataOnlyFixture(t *testing.T) {
	t.Helper()
	registerPrefabSchema()
	f, err := os.Open("testdata/data-only.god.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := RegisterDataOnly(f); err != nil {
		t.Fatal(err)
	}
}

func TestCheckComponentsDataOnly(t *testing.T) {
	loadDataOnlyFixture(t)
	tests := []struct {
		name  string
		comps string
		want  string // empty: no error
	}{
		{"data-only passes", `{"x.Loot":{"Gold":1},"sample.Health":{"Cur":1,"Max":2}}`, ""},
		{"two data-only", `{"sample.Health":{"Cur":1,"Max":2},"sample.Tint":{"Icon":"a.png"}}`, ""},
		{"wrong type", `{"sample.Health":{"Cur":"a","Max":2}}`, "sample.Health"},
		{"enum", `{"sample.Health":{"Cur":1,"Max":2,"Kind":7}}`, "sample.Health"},
		{"required property", `{"sample.Health":{"Cur":1}}`, "sample.Health"},
		{"null", `{"sample.Health":null}`, ""},
		{"unknown key", `{"sample.Health":{"Cur":1,"Max":2},"sample.Typo":{}}`, "component sample.Typo is not registered"},
		{"with registered ones", `{"x.Loot":{"Gold":1},"t.Sprite":{"ID":"a"},"t.Pos":{"X":1,"Y":2},"sample.Health":{"Cur":1,"Max":2}}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckComponents(parseRawMap(t, tt.comps))
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestDataOnlyRegisteredWins(t *testing.T) {
	loadDataOnlyFixture(t)
	// The fixture lists x.Loot with a string schema; the registered one stays.
	if _, ok := DataOnlyComponent("x.Loot"); ok {
		t.Fatal("registered component reported as data-only")
	}
	if _, ok := DataOnlyComponent("sample.Health"); !ok {
		t.Fatal("sample.Health is not data-only")
	}
	if _, ok := DataOnlyComponent("sample.Nope"); ok {
		t.Fatal("unknown key reported")
	}
	if err := CheckComponents(parseRawMap(t, `{"x.Loot":{"Gold":1},"sample.Health":{"Cur":1,"Max":2}}`)); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterDataOnlyErrors(t *testing.T) {
	registerPrefabSchema()
	tests := []struct{ name, in, want string }{
		{"not json", `x`, "data-only file"},
		{"version", `{"version":1}`, "unsupported version 1"},
		{"no schema", `{"version":0,"components":[{"group":"g","name":"N"}]}`, "has no schema"},
		{"no name", `{"version":0,"components":[{"group":"g","schema":{"type":"object"}}]}`, `name "" must be an identifier`},
		{"bad group", `{"version":0,"components":[{"group":"G","name":"N","schema":{"type":"object"}}]}`, `group "G" must be a lower-case word`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := RegisterDataOnly(strings.NewReader(tt.in))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
	// Registering the fixture again is a no-op.
	loadDataOnlyFixture(t)
	loadDataOnlyFixture(t)
}

const mobPrefab = `{"objects":[{"id":"self","components":{
	"x.Loot": {"Gold": 0},
	"sample.Health": {"Cur": 5, "Max": 5}
}}]}`

const bigMobPrefab = `{"objects":[{"runtime/prefab":"mob","components":{
	"sample.Health": {"Max": 9},
	"sample.Tint": {"Icon": "red.png"}
}}]}`

func TestDataOnlyPrefabs(t *testing.T) {
	loadDataOnlyFixture(t)
	m := PrefabMap{}
	if err := m.Add("mob", []byte(mobPrefab)); err != nil {
		t.Fatal(err)
	}
	if err := m.Add("bigmob", []byte(bigMobPrefab)); err != nil {
		t.Fatalf("variant whose base holds data-only components: %v", err)
	}
	w := ecs.NewWorld()
	SetAssetResolver(w, &fakeResolver{})
	SetPrefabSource(w, m)

	for _, key := range []string{"mob", "bigmob"} {
		p, err := lookupPrefab(m, key)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Bind(w, nil); err != nil {
			t.Fatalf("Bind %s: %v", key, err)
		}
		objs, err := p.ExpandInstance(PrefabEntry{ID: "a"})
		if err != nil {
			t.Fatalf("ExpandInstance %s: %v", key, err)
		}
		if len(objs) != 1 || objs[0].Components["sample.Health"] == nil {
			t.Fatalf("%s: expanded %+v lost the data-only component", key, objs)
		}
	}
	p, _ := lookupPrefab(m, "bigmob")
	objs, _ := p.ExpandInstance(PrefabEntry{ID: "a"})
	if got := string(objs[0].Components["sample.Health"]); !strings.Contains(got, `"Max":9`) || !strings.Contains(got, `"Cur":5`) {
		t.Fatalf("merged data-only value = %s", got)
	}
	if _, ok := objs[0].Components["sample.Tint"]; !ok {
		t.Fatal("variant's data-only component missing")
	}
}

func parseRawMap(t *testing.T, s string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// ungroupedGOD is a GOD file as wpix gen writes it for a package without a
// group: an ungrouped component and the foreign component x.Loot repeated
// from its package.
const ungroupedGOD = `{"version":0,"components":[
{"group":"x","name":"Loot","schema":{"type":"object"}},
{"name":"Pickup","schema":{"type":"object","properties":{"Value":{"type":"integer"}}}}]}`

func TestRegisterDataOnlyUngrouped(t *testing.T) {
	registerPrefabSchema()
	if err := RegisterDataOnly(strings.NewReader(ungroupedGOD)); err != nil {
		t.Fatal(err)
	}
	if _, ok := DataOnlyComponent("Pickup"); !ok {
		t.Fatal("Pickup is not data-only")
	}
	if err := CheckComponents(parseRawMap(t, `{"x.Loot":{"Gold":1},"Pickup":{"Value":2}}`)); err != nil {
		t.Fatal(err)
	}
}

// TestRegisterDataOnlySkipsBadEntries: a bad entry is reported and skipped,
// and the rest of the file is still recorded.
func TestRegisterDataOnlySkipsBadEntries(t *testing.T) {
	registerPrefabSchema()
	in := `{"version":0,"components":[
{"name":"Broken"},
{"name":"Fine","schema":{"type":"object"}}]}`
	err := RegisterDataOnly(strings.NewReader(in))
	if err == nil || !strings.Contains(err.Error(), "component Broken has no schema") {
		t.Fatalf("error = %v", err)
	}
	if _, ok := DataOnlyComponent("Fine"); !ok {
		t.Fatal("Fine was not recorded")
	}
}
