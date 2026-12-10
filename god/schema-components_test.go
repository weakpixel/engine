package god

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
)

// loadSchemaComponentsFixture registers the pf test components and the
// fixture GOD file, whose sc.* components no package registers, and
// returns RegisterSchemaComponents' error.
func loadSchemaComponentsFixture(t *testing.T) error {
	t.Helper()
	registerPrefabSchema()
	f, err := os.Open("testdata/schema-components.god.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	return RegisterSchemaComponents(f)
}

func TestRegisterSchemaComponents(t *testing.T) {
	err := loadSchemaComponentsFixture(t)
	for _, want := range []string{
		`components[6] "sc.lower"`,
		"god: component sc.Odd is data only: $.my-field: property name is not a Go identifier",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %q", err, want)
		}
	}

	if c, _ := LookupComponent("x", "Loot"); c.GoType != "god.pfLoot" {
		t.Errorf("x.Loot = %q, want the registered type", c.GoType)
	}
	if _, ok := DataOnlyComponent("sc.Odd"); !ok {
		t.Error("sc.Odd, which cannot be built, is not data only")
	}
	if _, ok := LookupComponent("sc", "lower"); ok {
		t.Error("a bad key was registered")
	}
	ids := map[ecs.ComponentID]string{}
	for _, key := range []string{"Armor", "Shield", "Enemy", "Friend"} {
		c, ok := LookupComponent("sc", key)
		if !ok {
			t.Fatalf("sc.%s is not registered", key)
		}
		if prev, dup := ids[c.RuntimeID]; dup {
			t.Errorf("sc.%s and sc.%s share component ID %d", key, prev, c.RuntimeID)
		}
		ids[c.RuntimeID] = key
		if _, ok := DataOnlyComponent("sc." + key); ok {
			t.Errorf("sc.%s is also data only", key)
		}
	}

	// Again: nothing changes, and the file's problems are reported again.
	armor, _ := LookupComponent("sc", "Armor")
	if again := loadSchemaComponentsFixture(t); again == nil || again.Error() != err.Error() {
		t.Errorf("second registration error = %v, want %v", again, err)
	}
	if c, _ := LookupComponent("sc", "Armor"); c.RuntimeID != armor.RuntimeID {
		t.Error("the second registration replaced sc.Armor")
	}
}

func TestSchemaComponentsInWorld(t *testing.T) {
	loadSchemaComponentsFixture(t)
	world := ecs.NewWorld()
	SetAssetResolver(world, failingResolver{})
	doc := `{"objects":[
		{"id":"a","components":{"sc.Armor":{"Value":3,"Dir":{"U":1,"V":2},"Owner":"b","Icon":"chars/hero.png","Extra":{"any":[1,"x"]}},"sc.Enemy":{}}},
		{"id":"b","components":{"sc.Shield":{"Value":5}}}
	]}`
	objs, err := Deserialize(world, strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	armor, _ := LookupComponent("sc", "Armor")
	enemy, _ := LookupComponent("sc", "Enemy")
	shield, _ := LookupComponent("sc", "Shield")
	if world.GetCompOrNil(objs[0].Entity, enemy.RuntimeID) == nil {
		t.Fatal("the tag sc.Enemy is not in the world")
	}
	if world.GetCompOrNil(objs[0].Entity, shield.RuntimeID) != nil || world.GetCompOrNil(objs[1].Entity, armor.RuntimeID) != nil {
		t.Fatal("a component landed on the wrong entity")
	}
	v := reflect.ValueOf(world.GetCompOrNil(objs[0].Entity, armor.RuntimeID)).Elem()
	if got := v.FieldByName("Value").Interface(); got != int32(3) {
		t.Errorf("Value = %v", got)
	}
	if got := v.FieldByName("Dir").Interface(); got != (scVec{1, 2}) {
		t.Errorf("Dir = %#v, want the registered value type", got)
	}
	if got := v.FieldByName("Owner").Interface(); got != objs[1].Entity {
		t.Errorf("Owner = %v, want the entity of b %v", got, objs[1].Entity)
	}
	if got := v.FieldByName("Icon").Interface(); got != "chars/hero.png" {
		t.Errorf("Icon = %v, want the key as written", got)
	}

	var buf strings.Builder
	if err := Serialize(world, &buf, objs...); err != nil {
		t.Fatal(err)
	}
	want := `{"objects":[{"id":"a","components":{"sc.Armor":{"Dir":{"U":1,"V":2},"Extra":{"any":[1,"x"]},"Icon":"chars/hero.png","Owner":"b","Value":3},"sc.Enemy":{}}},{"id":"b","components":{"sc.Shield":{"Value":5}}}]}`
	if got := buf.String(); !jsonSame(got, want) {
		t.Fatalf("Serialize =\n%s\nwant\n%s", got, want)
	}
}

// failingResolver fails every asset: schema components keep asset keys as
// strings and never call it.
type failingResolver struct{}

func (failingResolver) ResolveAsset(kind, path string) (any, error) {
	return nil, os.ErrNotExist
}

func (failingResolver) AssetKey(kind string, h any) (string, error) {
	return "", os.ErrNotExist
}

func jsonSame(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}
