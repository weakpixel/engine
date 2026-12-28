package god

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// featureCase is one case of testdata/features.json.
type featureCase struct {
	Name       string                     `json:"name"`
	Components map[string]json.RawMessage `json:"components"`
	On         []string                   `json:"on"`
	Toggle     *struct {
		Feature string `json:"feature"`
		On      bool   `json:"on"`
	} `json:"toggle"`
	Add       map[string]json.RawMessage `json:"add"`
	Set       map[string]json.RawMessage `json:"set"`
	Remove    []string                   `json:"remove"`
	Edited    []string                   `json:"edited"`
	TurnedOn  []string                   `json:"turnedOn"`
	TurnedOff []string                   `json:"turnedOff"`
	Error     string                     `json:"error"`
}

// loadFeatureFixture registers testdata/features.json as data only and
// returns its cases.
func loadFeatureFixture(t *testing.T) []featureCase {
	t.Helper()
	data, err := os.ReadFile("testdata/features.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := RegisterDataOnly(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []featureCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f.Cases
}

func TestFeatureRules(t *testing.T) {
	for _, tc := range loadFeatureFixture(t) {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.Toggle == nil {
				checkStates(t, tc)
				return
			}
			ch, err := ToggleFeature(tc.Components, tc.Toggle.Feature, tc.Toggle.On)
			if tc.Error != "" {
				if err == nil || !strings.Contains(err.Error(), tc.Error) {
					t.Fatalf("error = %v, want %q", err, tc.Error)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkJSONMap(t, "add", ch.Add, tc.Add)
			checkJSONMap(t, "set", ch.Set, tc.Set)
			checkKeys(t, "remove", ch.Remove, tc.Remove)
			checkKeys(t, "edited", ch.Edited, tc.Edited)
			checkKeys(t, "turnedOn", ch.On, tc.TurnedOn)
			checkKeys(t, "turnedOff", ch.Off, tc.TurnedOff)
		})
	}
}

func checkStates(t *testing.T, tc featureCase) {
	t.Helper()
	var on []string
	for _, st := range FeatureStates(tc.Components) {
		if !strings.HasPrefix(st.Key, "fx.") {
			continue // features other tests registered
		}
		if st.On {
			on = append(on, st.Key)
		}
	}
	checkKeys(t, "on", on, tc.On)
}

func checkKeys(t *testing.T, what string, got, want []string) {
	t.Helper()
	got, want = slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func checkJSONMap(t *testing.T, what string, got, want map[string]json.RawMessage) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s = %s, want %s", what, mapString(got), mapString(want))
		return
	}
	for k, w := range want {
		if !sameJSON(got[k], w) {
			t.Errorf("%s[%s] = %s, want %s", what, k, got[k], w)
		}
	}
}

func mapString(m map[string]json.RawMessage) string {
	out, _ := json.Marshal(m)
	return string(out)
}

// TestFeatureCatalogFixture runs the fixture's cases through a catalog
// built from the file itself, not from the registries, as an editor builds
// one from a game's ready message.
func TestFeatureCatalogFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/features.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Components []ComponentSchema `json:"components"`
		Features   []Feature         `json:"features"`
		Cases      []featureCase     `json:"cases"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	cat := FeatureCatalog{
		Features: f.Features,
		Schema: func(key string) *TypeSchema {
			for _, c := range f.Components {
				if c.Key() == key {
					return c.Schema
				}
			}
			return nil
		},
	}
	for _, tc := range f.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.Toggle == nil {
				var on []string
				for _, st := range cat.States(tc.Components) {
					if st.On {
						on = append(on, st.Key)
					}
				}
				checkKeys(t, "on", on, tc.On)
				return
			}
			ch, err := cat.Toggle(tc.Components, tc.Toggle.Feature, tc.Toggle.On)
			if tc.Error != "" {
				if err == nil || !strings.Contains(err.Error(), tc.Error) {
					t.Fatalf("error = %v, want %q", err, tc.Error)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkJSONMap(t, "add", ch.Add, tc.Add)
			checkJSONMap(t, "set", ch.Set, tc.Set)
			checkKeys(t, "remove", ch.Remove, tc.Remove)
			checkKeys(t, "edited", ch.Edited, tc.Edited)
			checkKeys(t, "turnedOn", ch.On, tc.TurnedOn)
			checkKeys(t, "turnedOff", ch.Off, tc.TurnedOff)
		})
	}
}

func TestFeatureCatalogApply(t *testing.T) {
	loadFeatureFixture(t)
	cat := RegisteredFeatures()
	tests := []struct {
		name   string
		preset Preset
		want   map[string]json.RawMessage
		err    string
	}{
		{"features in order", Preset{Name: "Crate", Features: []string{"fx.Animation", "fx.Kinematic"}},
			map[string]json.RawMessage{"fx.Pos": json.RawMessage(`{"X":1}`), "fx.Sprite": json.RawMessage(`{}`), "fx.Anim": json.RawMessage(`{}`),
				"fx.Collider": json.RawMessage(`{}`), "fx.Body": json.RawMessage(`{"Kind":1}`), "fx.Vel": json.RawMessage(`{}`), "fx.Contacts": json.RawMessage(`{}`)}, ""},
		{"a later feature of a group wins", Preset{Name: "Ball", Features: []string{"fx.Kinematic", "fx.Dynamic"}},
			map[string]json.RawMessage{"fx.Pos": json.RawMessage(`{"X":1}`), "fx.Collider": json.RawMessage(`{}`), "fx.Body": json.RawMessage(`{}`),
				"fx.Vel": json.RawMessage(`{}`), "fx.Contacts": json.RawMessage(`{}`)}, ""},
		{"components merge over the features", Preset{Name: "Heavy", Features: []string{"fx.Dynamic"}, Components: []FeatureComponent{
			{Component: "fx.Body", Init: json.RawMessage(`{"Mass":5}`)}, {Component: "fx.Pos", Init: json.RawMessage(`{"Y":2}`)}, {Component: "fx.Sprite"}}},
			map[string]json.RawMessage{"fx.Pos": json.RawMessage(`{"X":1,"Y":2}`), "fx.Collider": json.RawMessage(`{}`), "fx.Body": json.RawMessage(`{"Mass":5}`),
				"fx.Vel": json.RawMessage(`{}`), "fx.Contacts": json.RawMessage(`{}`), "fx.Sprite": json.RawMessage(`{}`)}, ""},
		{"unknown feature", Preset{Name: "Bad", Features: []string{"fx.Nope"}}, nil, `preset "Bad"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base := map[string]json.RawMessage{"fx.Pos": json.RawMessage(`{"X":1}`)}
			got, err := cat.Apply(base, tc.preset)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("error = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkJSONMap(t, "components", got, tc.want)
			if string(base["fx.Pos"]) != `{"X":1}` || len(base) != 1 {
				t.Errorf("base changed: %v", base)
			}
		})
	}
}
