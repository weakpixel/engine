package god

import (
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// Feature is a named bundle of components an editor turns on and off as
// one, such as "Animation" (an Animator) or "Dynamic body" (a PhysicsBody of
// kind Dynamic, a Velocity and Contacts). Features are editor data only: no
// run-time code reads them, and a level or prefab file never names one. An
// object has a feature when it holds the feature's components (see
// [FeatureStates]), so files, saves and entities spawned in code need
// nothing new.
//
// The +game:feature marker declares one; the generator registers it with
// [RegisterFeature] and writes it to the package's GOD file.
type Feature struct {
	// Group and Name identify the feature, with the naming rule of
	// components ([CheckKey]), in a registry of its own.
	Group string `json:"group,omitempty"`
	Name  string `json:"name"`

	// Label is the text an editor shows ("Dynamic body").
	Label string `json:"label"`
	// Category groups features in an editor ("Look", "Physics").
	Category string `json:"category,omitempty"`
	// Doc is the doc comment of the feature's Go type. Documentation only.
	Doc string `json:"doc,omitempty"`
	// GoType is the feature's Go struct, "importpath.Type". Documentation
	// only.
	GoType string `json:"goType,omitempty"`

	// OneOf names a group of features of which an object has at most one
	// ("Movement": Mover, Kinematic body, Dynamic body). Empty for none.
	OneOf string `json:"oneOf,omitempty"`
	// Requires are the keys of the features this one needs: turning it on
	// turns them on, turning one of them off turns this one off.
	Requires []string `json:"requires,omitempty"`

	// Components are what the feature adds, in declaration order.
	Components []FeatureComponent `json:"components"`
}

// Key returns the feature's key: Name, or "Group.Name".
func (f Feature) Key() string { return ComponentKey(f.Group, f.Name) }

// FeatureComponent is a component of a [Feature] or [Preset] with the
// values it starts with beyond the component's defaults.
type FeatureComponent struct {
	// Component is the component's key, Name or "group.Name".
	Component string `json:"component"`
	// Init is a JSON object of field values (nested objects for nested
	// fields) the component starts with, nil for its defaults. In a
	// [Feature] of a oneOf group, a field whose Init differs between the
	// group's features that share the component tells them apart (see
	// [FeatureStates]).
	Init json.RawMessage `json:"init,omitempty"`
}

// Preset is a starting point an editor offers for a new object or prefab:
// a base class with some features on, and optional start values. It is
// copied into the new object, never linked to it. The +game:preset marker
// declares one.
type Preset struct {
	// Group and Name identify the preset ([CheckKey] rule), in a registry
	// of its own.
	Group string `json:"group,omitempty"`
	Name  string `json:"name"`

	// Label is the text an editor shows ("Physics crate").
	Label string `json:"label"`
	// Category groups presets in an editor. Empty for none.
	Category string `json:"category,omitempty"`
	// Doc is the doc comment of the preset's Go type. Documentation only.
	Doc string `json:"doc,omitempty"`
	// GoType is the preset's Go struct. Documentation only.
	GoType string `json:"goType,omitempty"`

	// Base is the key of the class the new object gets (a class with
	// [Schema.Base] set, such as "Object").
	Base string `json:"base"`
	// Features are the keys of the features that are on, with what they
	// require, in declaration order.
	Features []string `json:"features"`
	// Components are extra components, or start values that replace a
	// feature's Init for the same component.
	Components []FeatureComponent `json:"components,omitempty"`
}

// Key returns the preset's key: Name, or "Group.Name".
func (p Preset) Key() string { return ComponentKey(p.Group, p.Name) }

var featureRegistry = struct {
	sync.RWMutex
	features map[string]Feature
	presets  map[string]Preset
}{features: map[string]Feature{}, presets: map[string]Preset{}}

// RegisterFeature registers f under its key. Registering an identical
// definition again is a no-op (Doc and GoType are not compared), so every
// package whose GOD file repeats it may register it. It panics with
// "god: feature <key>: ..." if the key breaks the naming rule, a label or a
// component is missing, a component key is invalid or repeated, or a
// different definition holds the key.
func RegisterFeature(f Feature) {
	key := f.Key()
	if msg := checkFeature(f.Group, f.Name, f.Label, f.Requires, f.Components); msg != "" {
		panic(fmt.Sprintf("god: feature %q: %s", key, msg))
	}
	if len(f.Components) == 0 {
		panic(fmt.Sprintf("god: feature %q: no components", key))
	}
	featureRegistry.Lock()
	defer featureRegistry.Unlock()
	if prev, ok := featureRegistry.features[key]; ok {
		if !sameFeature(prev, f) {
			panic(fmt.Sprintf("god: feature %q is already registered with a different definition", key))
		}
		return
	}
	featureRegistry.features[key] = f
}

// RegisterPreset registers p under its key, with the rules of
// [RegisterFeature] ("god: preset <key>: ..."). It also panics when Base is
// not a valid key. The features and the base class need not be registered
// yet: packages register in any order, and editors check them.
func RegisterPreset(p Preset) {
	key := p.Key()
	msg := checkFeature(p.Group, p.Name, p.Label, p.Features, p.Components)
	if msg == "" {
		if g, n := SplitKey(p.Base); CheckKey(g, n) != "" {
			msg = "base " + quote(p.Base) + ": " + CheckKey(g, n)
		}
	}
	if msg != "" {
		panic(fmt.Sprintf("god: preset %q: %s", key, msg))
	}
	featureRegistry.Lock()
	defer featureRegistry.Unlock()
	if prev, ok := featureRegistry.presets[key]; ok {
		if !samePreset(prev, p) {
			panic(fmt.Sprintf("god: preset %q is already registered with a different definition", key))
		}
		return
	}
	featureRegistry.presets[key] = p
}

// checkFeature returns what is wrong with the parts features and presets
// share, or "".
func checkFeature(group, name, label string, refs []string, comps []FeatureComponent) string {
	if msg := CheckKey(group, name); msg != "" {
		return msg
	}
	if label == "" {
		return "no label"
	}
	for _, r := range refs {
		if g, n := SplitKey(r); CheckKey(g, n) != "" {
			return "feature key " + quote(r) + ": " + CheckKey(g, n)
		}
	}
	seen := map[string]bool{}
	for _, c := range comps {
		g, n := SplitKey(c.Component)
		switch {
		case CheckKey(g, n) != "":
			return "component " + quote(c.Component) + ": " + CheckKey(g, n)
		case seen[c.Component]:
			return "component " + c.Component + " is listed twice"
		case len(c.Init) > 0 && !isJSONObject(c.Init):
			return "component " + c.Component + ": init is not a JSON object"
		}
		seen[c.Component] = true
	}
	return ""
}

func sameFeature(a, b Feature) bool {
	a.Doc, a.GoType, b.Doc, b.GoType = "", "", "", ""
	return reflect.DeepEqual(normalizeFeature(a), normalizeFeature(b))
}

func samePreset(a, b Preset) bool {
	a.Doc, a.GoType, b.Doc, b.GoType = "", "", "", ""
	return a.Base == b.Base && a.Label == b.Label && a.Category == b.Category &&
		slices.Equal(a.Features, b.Features) && sameFeatureComponents(a.Components, b.Components)
}

// normalizeFeature compacts the Init JSON, so formatting does not count.
func normalizeFeature(f Feature) Feature {
	f.Components = compactInits(f.Components)
	return f
}

func sameFeatureComponents(a, b []FeatureComponent) bool {
	return reflect.DeepEqual(compactInits(a), compactInits(b))
}

func compactInits(cs []FeatureComponent) []FeatureComponent {
	out := slices.Clone(cs)
	for i := range out {
		out[i].Init = canonicalJSON(out[i].Init)
	}
	return out
}

// canonicalJSON returns raw re-encoded with sorted keys and no spaces, or
// raw itself when it does not parse, so formatting never makes two
// definitions differ.
func canonicalJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return raw
	}
	out, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}

// LookupFeature returns the feature registered under key (Name or
// "group.Name").
func LookupFeature(key string) (Feature, bool) {
	featureRegistry.RLock()
	defer featureRegistry.RUnlock()
	f, ok := featureRegistry.features[key]
	return f, ok
}

// Features returns every registered feature, sorted by key. It iterates a
// snapshot, like [Schemas].
func Features() iter.Seq[Feature] {
	featureRegistry.RLock()
	list := slices.Collect(maps.Values(featureRegistry.features))
	featureRegistry.RUnlock()
	slices.SortFunc(list, func(a, b Feature) int { return strings.Compare(a.Key(), b.Key()) })
	return slices.Values(list)
}

// Presets returns every registered preset, sorted by key. It iterates a
// snapshot, like [Schemas].
func Presets() iter.Seq[Preset] {
	featureRegistry.RLock()
	list := slices.Collect(maps.Values(featureRegistry.presets))
	featureRegistry.RUnlock()
	slices.SortFunc(list, func(a, b Preset) int { return strings.Compare(a.Key(), b.Key()) })
	return slices.Values(list)
}

// registerFileFeatures records the features and presets of a GOD file read
// as data only (see [RegisterDataOnly]): a bad entry is an error, and an
// entry for a key the program registered is ignored, like a registered
// component.
func registerFileFeatures(features []Feature, presets []Preset) []error {
	var errs []error
	featureRegistry.Lock()
	defer featureRegistry.Unlock()
	for _, f := range features {
		msg := checkFeature(f.Group, f.Name, f.Label, f.Requires, f.Components)
		if msg == "" && len(f.Components) == 0 {
			msg = "no components"
		}
		if msg != "" {
			errs = append(errs, fmt.Errorf("god: data-only feature %q: %s", f.Key(), msg))
			continue
		}
		if _, ok := featureRegistry.features[f.Key()]; !ok {
			featureRegistry.features[f.Key()] = f
		}
	}
	for _, p := range presets {
		if msg := checkFeature(p.Group, p.Name, p.Label, p.Features, p.Components); msg != "" {
			errs = append(errs, fmt.Errorf("god: data-only preset %q: %s", p.Key(), msg))
			continue
		}
		if _, ok := featureRegistry.presets[p.Key()]; !ok {
			featureRegistry.presets[p.Key()] = p
		}
	}
	return errs
}
