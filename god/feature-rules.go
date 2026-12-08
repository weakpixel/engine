package god

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// FeatureState is how a registered [Feature] stands on one object.
type FeatureState struct {
	// Key is the feature's key.
	Key string
	// On reports that the object holds the feature's components with its
	// selector values (see [FeatureStates]).
	On bool
	// Locked reports that the object's class requires every component of
	// the feature: it is on and cannot be turned off.
	Locked bool
}

// FeatureChange is what turning a feature on or off does to an object's
// components ([ToggleFeature]). A host applies it to its document as one
// edit.
type FeatureChange struct {
	// Add are the components to add, keyed by component key, each with its
	// value: the feature's start values, pruned against the component's
	// defaults ({} for none).
	Add map[string]json.RawMessage
	// Set are JSON merge patches for components the object keeps: the
	// selector fields that tell features of a oneOf group apart ("Kind").
	Set map[string]json.RawMessage
	// Remove are the keys of the components to remove, sorted.
	Remove []string
	// Edited are the keys among Remove whose values differ from the
	// component's defaults, sorted: an editor asks before it drops them.
	Edited []string
	// On and Off are the keys of the features the change turns on and off,
	// the requested one included, sorted.
	On, Off []string
}

// errFeature prefixes the errors of the rules.
var errFeature = errors.New("god: feature")

// FeatureStates returns the state of every registered feature (see
// [Features]) for an object of class (its key, Name or "group.Name") that
// holds components (keyed by component key; a JSON null counts as absent,
// as in a prefab override that removes a component), in key order.
// It is [FeatureCatalog.States] over the registries ([RegisteredFeatures]).
//
// A feature is on when the object holds all its components and every
// selector field has the feature's value. A selector is a top-level field
// of a component whose Init differs between the features of one OneOf
// group that list that component; values are compared after filling the
// component's defaults, so a file that leaves Kind out matches Kind 0. Of
// the features of one OneOf group at most one is on: the one with the most
// components, then the first by key.
//
// Not for per-tick paths: it parses component values.
func FeatureStates(class string, components map[string]json.RawMessage) []FeatureState {
	return RegisteredFeatures().States(class, components)
}

// ToggleFeature returns what turning the feature key on (on true) or off
// does to an object of class holding components (as for [FeatureStates]).
// It is [FeatureCatalog.Toggle] over the registries ([RegisteredFeatures]).
//
// Turning a feature on adds its missing components with their start
// values, sets its selector fields on components the object keeps, turns
// on what it requires (transitively), and turns off the other feature of
// each OneOf group it or a requirement belongs to. Turning a feature off
// turns off the features that require it, then removes the components of
// every feature turned off, except those the class requires and those a
// feature that stays on lists. A feature already in the asked state gives
// an empty change.
//
// It returns an error for an unknown feature and for turning off a locked
// one (see [FeatureState]). Not for per-tick paths.
func ToggleFeature(class string, components map[string]json.RawMessage, key string, on bool) (FeatureChange, error) {
	return RegisteredFeatures().Toggle(class, components, key, on)
}

// FeatureCatalog is what the feature rules read: the features, the
// required components of a class and the schema of a component type. A
// host that holds a game's catalog outside this process's registries (an
// editor that reads it from the game's ready message) builds one of its
// own; [RegisteredFeatures] is the one of the registries.
type FeatureCatalog struct {
	// Features are the features, in any order.
	Features []Feature
	// Required returns the keys of the components class requires, nil for
	// an unknown class. A nil func requires none.
	Required func(class string) []string
	// Schema returns the schema of the component type key, nil when
	// unknown (its values are then compared as they are). A nil func knows
	// none.
	Schema func(key string) *TypeSchema
}

// RegisteredFeatures returns the catalog of the registries: the registered
// features, the classes and component types registered or read as data
// only ([RegisterDataOnly]). It reads the registries when its funcs run.
func RegisteredFeatures() FeatureCatalog {
	return FeatureCatalog{
		Features: slices.Collect(Features()),
		Required: func(class string) []string { return slices.Sorted(maps.Keys(classRequired(class))) },
		Schema:   componentTypeSchema,
	}
}

// States returns the state of every feature of the catalog for an object
// of class holding components, in key order, by the rules of
// [FeatureStates].
func (fc FeatureCatalog) States(class string, components map[string]json.RawMessage) []FeatureState {
	idx := fc.index()
	present := presentComponents(components)
	on := idx.onSet(present, components)
	required := idx.required(class)
	out := make([]FeatureState, 0, len(idx.list))
	for _, f := range idx.list {
		st := FeatureState{Key: f.Key(), On: on[f.Key()]}
		st.Locked = st.On && len(f.Components) > 0 && allIn(f.Components, required)
		out = append(out, st)
	}
	return out
}

// Toggle returns what turning the feature key on or off does to an object
// of class holding components, by the rules and with the errors of
// [ToggleFeature].
func (fc FeatureCatalog) Toggle(class string, components map[string]json.RawMessage, key string, on bool) (FeatureChange, error) {
	idx := fc.index()
	f, ok := idx.byKey[key]
	if !ok {
		return FeatureChange{}, fmt.Errorf("%w %q is not registered", errFeature, key)
	}
	present := presentComponents(components)
	before := idx.onSet(present, components)
	required := idx.required(class)
	if before[key] == on {
		return FeatureChange{}, nil
	}
	after := maps.Clone(before)
	if on {
		for _, k := range idx.closure(f) {
			after[k] = true
			for _, other := range idx.group(idx.byKey[k]) {
				if other.Key() != k {
					after[other.Key()] = false
				}
			}
		}
	} else {
		if len(f.Components) > 0 && allIn(f.Components, required) {
			return FeatureChange{}, fmt.Errorf("%w %q is required by class %s and cannot be turned off", errFeature, key, class)
		}
		after[key] = false
	}
	// A feature whose requirement goes off goes off too, until nothing
	// changes (requirements form no cycle, so this ends).
	for changed := true; changed; {
		changed = false
		for _, g := range idx.list {
			if !after[g.Key()] {
				continue
			}
			for _, r := range g.Requires {
				if !after[r] {
					after[g.Key()], changed = false, true
					break
				}
			}
		}
	}
	return idx.change(before, after, present, components, required), nil
}

// featureIndex is a catalog's features, sorted by key, for one call.
type featureIndex struct {
	list    []Feature
	byKey   map[string]Feature
	catalog FeatureCatalog
}

func (fc FeatureCatalog) index() *featureIndex {
	idx := &featureIndex{byKey: map[string]Feature{}, catalog: fc}
	idx.list = slices.Clone(fc.Features)
	slices.SortFunc(idx.list, func(a, b Feature) int { return strings.Compare(a.Key(), b.Key()) })
	for _, f := range idx.list {
		idx.byKey[f.Key()] = f
	}
	return idx
}

// required returns the keys of the components class requires.
func (idx *featureIndex) required(class string) map[string]bool {
	out := map[string]bool{}
	if idx.catalog.Required != nil {
		for _, k := range idx.catalog.Required(class) {
			out[k] = true
		}
	}
	return out
}

// schema returns the schema of the component type key, or nil.
func (idx *featureIndex) schema(key string) *TypeSchema {
	if idx.catalog.Schema == nil {
		return nil
	}
	return idx.catalog.Schema(key)
}

// group returns the features of f's OneOf group (f alone without one).
func (idx *featureIndex) group(f Feature) []Feature {
	if f.OneOf == "" {
		return []Feature{f}
	}
	var out []Feature
	for _, g := range idx.list {
		if g.OneOf == f.OneOf {
			out = append(out, g)
		}
	}
	return out
}

// closure returns f's key and the keys of what it requires, transitively,
// each once. Unknown requirements are skipped.
func (idx *featureIndex) closure(f Feature) []string {
	keys := []string{f.Key()}
	for i := 0; i < len(keys); i++ {
		g, ok := idx.byKey[keys[i]]
		if !ok {
			continue
		}
		for _, r := range g.Requires {
			if _, known := idx.byKey[r]; known && !slices.Contains(keys, r) {
				keys = append(keys, r)
			}
		}
	}
	return keys
}

// selectors returns the selector fields of component comp in f: the
// top-level fields whose start values differ between f's OneOf group
// members that list comp, with f's value for each (the component's default
// where f's Init leaves it out).
func (idx *featureIndex) selectors(f Feature, comp string) map[string]json.RawMessage {
	if f.OneOf == "" {
		return nil
	}
	var inits []map[string]json.RawMessage
	for _, g := range idx.group(f) {
		if fc, ok := findFeatureComponent(g, comp); ok {
			inits = append(inits, idx.filledInit(comp, fc.Init))
		}
	}
	if len(inits) < 2 {
		return nil
	}
	mine, _ := findFeatureComponent(f, comp)
	own := idx.filledInit(comp, mine.Init)
	out := map[string]json.RawMessage{}
	for _, init := range inits {
		for k := range init {
			if _, done := out[k]; done {
				continue
			}
			for _, other := range inits {
				if !sameJSON(init[k], other[k]) {
					out[k] = own[k]
					break
				}
			}
		}
	}
	return out
}

// onSet returns which features are on, keyed by feature key.
func (idx *featureIndex) onSet(present map[string]bool, components map[string]json.RawMessage) map[string]bool {
	on := map[string]bool{}
	for _, f := range idx.list {
		on[f.Key()] = idx.matches(f, present, components)
	}
	// At most one per OneOf group: the most specific, then the first by key.
	for _, f := range idx.list {
		if f.OneOf == "" || !on[f.Key()] {
			continue
		}
		for _, g := range idx.group(f) {
			if g.Key() != f.Key() && on[g.Key()] && moreSpecific(g, f) {
				on[f.Key()] = false
				break
			}
		}
	}
	return on
}

func moreSpecific(a, b Feature) bool {
	if len(a.Components) != len(b.Components) {
		return len(a.Components) > len(b.Components)
	}
	return a.Key() < b.Key()
}

// matches reports whether the object holds f's components with its
// selector values.
func (idx *featureIndex) matches(f Feature, present map[string]bool, components map[string]json.RawMessage) bool {
	if len(f.Components) == 0 {
		return false
	}
	for _, fc := range f.Components {
		if !present[fc.Component] {
			return false
		}
		sel := idx.selectors(f, fc.Component)
		if len(sel) == 0 {
			continue
		}
		have := idx.filledInit(fc.Component, components[fc.Component])
		for k, want := range sel {
			if !sameJSON(have[k], want) {
				return false
			}
		}
	}
	return true
}

// change turns the before and after states into a FeatureChange.
func (idx *featureIndex) change(before, after map[string]bool, present map[string]bool, components map[string]json.RawMessage, required map[string]bool) FeatureChange {
	ch := FeatureChange{Add: map[string]json.RawMessage{}, Set: map[string]json.RawMessage{}}
	keep := maps.Clone(required)
	for _, f := range idx.list {
		if after[f.Key()] {
			for _, fc := range f.Components {
				keep[fc.Component] = true
			}
		}
	}
	for _, f := range idx.list {
		k := f.Key()
		switch {
		case after[k] && !before[k]:
			ch.On = append(ch.On, k)
			for _, fc := range f.Components {
				idx.addOrSelect(&ch, f, fc, present)
			}
		case before[k] && !after[k]:
			ch.Off = append(ch.Off, k)
			for _, fc := range f.Components {
				c := fc.Component
				if keep[c] || !present[c] || slices.Contains(ch.Remove, c) {
					continue
				}
				ch.Remove = append(ch.Remove, c)
				if idx.edited(c, components[c]) {
					ch.Edited = append(ch.Edited, c)
				}
			}
		}
	}
	slices.Sort(ch.Remove)
	slices.Sort(ch.Edited)
	return ch
}

// addOrSelect adds fc's component for feature f, or sets its selector
// fields when the object already has it.
func (idx *featureIndex) addOrSelect(ch *FeatureChange, f Feature, fc FeatureComponent, present map[string]bool) {
	c := fc.Component
	sel := idx.selectors(f, c)
	if present[c] {
		if len(sel) > 0 {
			ch.Set[c] = mergeObjects(ch.Set[c], sel)
		}
		return
	}
	value := json.RawMessage(`{}`)
	if len(fc.Init) > 0 {
		value = fc.Init
	}
	if prev, ok := ch.Add[c]; ok {
		// Two features turned on together list the component: the
		// selector of the one that has it wins over the other's defaults.
		value = mergeRaw(prev, value)
	}
	ch.Add[c] = idx.prunedValue(c, value)
}

// presentComponents returns the keys of components that are not null.
func presentComponents(components map[string]json.RawMessage) map[string]bool {
	out := make(map[string]bool, len(components))
	for k, v := range components {
		if !bytesIsNull(v) {
			out[k] = true
		}
	}
	return out
}

// classRequired returns the keys of the required components of class.
func classRequired(class string) map[string]bool {
	out := map[string]bool{}
	group, name := SplitKey(class)
	if s, ok := LookupSchema(group, name); ok {
		for _, c := range s.Components {
			if !c.Optional {
				out[c.Key()] = true
			}
		}
	}
	dataOnly.RLock()
	for _, c := range dataOnly.classes[class] {
		if !c.Optional {
			out[c.Key()] = true
		}
	}
	dataOnly.RUnlock()
	return out
}

func allIn(comps []FeatureComponent, set map[string]bool) bool {
	for _, c := range comps {
		if !set[c.Component] {
			return false
		}
	}
	return true
}

func findFeatureComponent(f Feature, comp string) (FeatureComponent, bool) {
	for _, fc := range f.Components {
		if fc.Component == comp {
			return fc, true
		}
	}
	return FeatureComponent{}, false
}

// componentTypeSchema returns the schema of the component type key,
// registered or data only, or nil.
func componentTypeSchema(key string) *TypeSchema {
	if rc, ok := registeredComponent(key); ok {
		return rc.Schema
	}
	if c, ok := DataOnlyComponent(key); ok {
		return c.Schema
	}
	return nil
}

// filledInit returns the top-level fields of value (an object, or empty)
// with the component's defaults filled in.
func (idx *featureIndex) filledInit(comp string, value json.RawMessage) map[string]json.RawMessage {
	if len(value) == 0 || bytesIsNull(value) {
		value = json.RawMessage(`{}`)
	}
	if s := idx.schema(comp); s != nil {
		if filled, err := s.Fill(value); err == nil {
			value = filled
		}
	}
	var m map[string]json.RawMessage
	_ = json.Unmarshal(value, &m)
	return m
}

// prunedValue is value without the fields equal to the component's
// defaults.
func (idx *featureIndex) prunedValue(comp string, value json.RawMessage) json.RawMessage {
	if s := idx.schema(comp); s != nil {
		if pruned, err := s.Prune(value); err == nil {
			return pruned
		}
	}
	return value
}

// edited reports whether value differs from the component's defaults.
func (idx *featureIndex) edited(comp string, value json.RawMessage) bool {
	p := idx.prunedValue(comp, value)
	var m map[string]json.RawMessage
	if json.Unmarshal(p, &m) == nil {
		return len(m) > 0
	}
	return !bytes.Equal(bytes.TrimSpace(p), []byte(`{}`))
}

func sameJSON(a, b json.RawMessage) bool {
	return bytes.Equal(canonicalJSON(a), canonicalJSON(b))
}

// mergeObjects adds the fields of sel to the JSON object patch.
func mergeObjects(patch json.RawMessage, sel map[string]json.RawMessage) json.RawMessage {
	m := map[string]json.RawMessage{}
	if len(patch) > 0 {
		_ = json.Unmarshal(patch, &m)
	}
	maps.Copy(m, sel)
	out, _ := json.Marshal(m)
	return out
}

// mergeRaw returns the top-level fields of a overlaid by those of b.
func mergeRaw(a, b json.RawMessage) json.RawMessage {
	var m, n map[string]json.RawMessage
	_ = json.Unmarshal(a, &m)
	_ = json.Unmarshal(b, &n)
	if m == nil {
		m = map[string]json.RawMessage{}
	}
	maps.Copy(m, n)
	out, _ := json.Marshal(m)
	return out
}
