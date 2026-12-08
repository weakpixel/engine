package god

import (
	"slices"
	"strings"
	"testing"
)

func TestRegisterFeature(t *testing.T) {
	f := Feature{Group: "ft", Name: "Glow", Label: "Glow", Category: "Look",
		Components: []FeatureComponent{{Component: "ft.Light", Init: []byte(`{"Power": 2}`)}}}
	RegisterFeature(f)
	// Identical again (docs and init formatting ignored) is a no-op.
	again := f
	again.Doc = "documented"
	again.Components = []FeatureComponent{{Component: "ft.Light", Init: []byte(`{"Power":2}`)}}
	RegisterFeature(again)
	got, ok := LookupFeature("ft.Glow")
	if !ok || got.Label != "Glow" {
		t.Fatalf("LookupFeature = %+v, %v", got, ok)
	}
	changed := f
	changed.Label = "Shine"
	mustPanic(t, `god: feature "ft.Glow" is already registered with a different definition`, func() { RegisterFeature(changed) })

	tests := []struct {
		name string
		f    Feature
		want string
	}{
		{"bad name", Feature{Name: "glow", Label: "x", Components: []FeatureComponent{{Component: "A"}}}, `god: feature "glow": name "glow" must be an identifier`},
		{"no label", Feature{Name: "NoLabel", Components: []FeatureComponent{{Component: "A"}}}, `god: feature "NoLabel": no label`},
		{"no components", Feature{Name: "Empty", Label: "x"}, `god: feature "Empty": no components`},
		{"bad component", Feature{Name: "BadComp", Label: "x", Components: []FeatureComponent{{Component: "a.b.C"}}}, `component "a.b.C"`},
		{"twice", Feature{Name: "Twice", Label: "x", Components: []FeatureComponent{{Component: "A"}, {Component: "A"}}}, "component A is listed twice"},
		{"init not object", Feature{Name: "Init", Label: "x", Components: []FeatureComponent{{Component: "A", Init: []byte(`3`)}}}, "init is not a JSON object"},
		{"bad requires", Feature{Name: "Req", Label: "x", Requires: []string{"bad key"}, Components: []FeatureComponent{{Component: "A"}}}, `feature key "bad key"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mustPanic(t, tt.want, func() { RegisterFeature(tt.f) })
		})
	}
}

func TestRegisterPreset(t *testing.T) {
	p := Preset{Group: "ft", Name: "Lamp", Label: "Lamp", Base: "Object", Features: []string{"ft.Glow"}}
	RegisterPreset(p)
	RegisterPreset(p)
	if !slices.ContainsFunc(slices.Collect(Presets()), func(x Preset) bool { return x.Key() == "ft.Lamp" }) {
		t.Fatal("Presets does not list ft.Lamp")
	}
	mustPanic(t, `god: preset "ft.Bad": base "lower"`, func() {
		RegisterPreset(Preset{Group: "ft", Name: "Bad", Label: "x", Base: "lower"})
	})
	changed := p
	changed.Base = "Visual"
	mustPanic(t, `god: preset "ft.Lamp" is already registered with a different definition`, func() { RegisterPreset(changed) })
}

func TestFeaturesSorted(t *testing.T) {
	RegisterFeature(Feature{Group: "fs", Name: "B", Label: "b", Components: []FeatureComponent{{Component: "A"}}})
	RegisterFeature(Feature{Group: "fs", Name: "A", Label: "a", Components: []FeatureComponent{{Component: "A"}}})
	var keys []string
	for f := range Features() {
		keys = append(keys, f.Key())
	}
	if !slices.IsSorted(keys) {
		t.Fatalf("Features() not sorted: %v", keys)
	}
}

func TestDataOnlyFeatures(t *testing.T) {
	RegisterFeature(Feature{Group: "fd", Name: "Kept", Label: "registered", Components: []FeatureComponent{{Component: "A"}}})
	in := `{"version":0,
"features":[
 {"group":"fd","name":"Pickup","label":"Pickup","components":[{"component":"fd.Coin","init":{"Value":1}}]},
 {"group":"fd","name":"Kept","label":"from the file","components":[{"component":"A"}]},
 {"group":"fd","name":"Broken","label":"","components":[{"component":"A"}]}],
"presets":[{"group":"fd","name":"Coin","label":"Coin","base":"Object","features":["fd.Pickup"]}]}`
	err := RegisterDataOnly(strings.NewReader(in))
	if err == nil || !strings.Contains(err.Error(), `god: data-only feature "fd.Broken": no label`) {
		t.Fatalf("error = %v, want the broken feature", err)
	}
	if f, ok := LookupFeature("fd.Pickup"); !ok || string(f.Components[0].Init) != `{"Value":1}` {
		t.Fatalf("fd.Pickup = %+v, %v", f, ok)
	}
	if f, _ := LookupFeature("fd.Kept"); f.Label != "registered" {
		t.Fatalf("a file replaced a registered feature: %+v", f)
	}
	if !slices.ContainsFunc(slices.Collect(Presets()), func(p Preset) bool { return p.Key() == "fd.Coin" }) {
		t.Fatal("the file's preset is not registered")
	}
}
