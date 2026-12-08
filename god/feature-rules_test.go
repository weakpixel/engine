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
	Class      string                     `json:"class"`
	Components map[string]json.RawMessage `json:"components"`
	On         []string                   `json:"on"`
	Locked     []string                   `json:"locked"`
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
			ch, err := ToggleFeature(tc.Class, tc.Components, tc.Toggle.Feature, tc.Toggle.On)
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
	var on, locked []string
	for _, st := range FeatureStates(tc.Class, tc.Components) {
		if !strings.HasPrefix(st.Key, "fx.") {
			continue // features other tests registered
		}
		if st.On {
			on = append(on, st.Key)
		}
		if st.Locked {
			locked = append(locked, st.Key)
		}
	}
	checkKeys(t, "on", on, tc.On)
	checkKeys(t, "locked", locked, tc.Locked)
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
		Objects    []Schema          `json:"objects"`
		Features   []Feature         `json:"features"`
		Cases      []featureCase     `json:"cases"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	cat := FeatureCatalog{
		Features: f.Features,
		Required: func(class string) []string {
			var out []string
			for _, o := range f.Objects {
				if ComponentKey(o.Group, o.Class) != class {
					continue
				}
				for _, c := range o.Components {
					if !c.Optional {
						out = append(out, c.Key())
					}
				}
			}
			return out
		},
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
				var on, locked []string
				for _, st := range cat.States(tc.Class, tc.Components) {
					if st.On {
						on = append(on, st.Key)
					}
					if st.Locked {
						locked = append(locked, st.Key)
					}
				}
				checkKeys(t, "on", on, tc.On)
				checkKeys(t, "locked", locked, tc.Locked)
				return
			}
			ch, err := cat.Toggle(tc.Class, tc.Components, tc.Toggle.Feature, tc.Toggle.On)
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
