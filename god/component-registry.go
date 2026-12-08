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

	"github.com/weakpixel/ecs"
)

// ComponentSchema describes a component type: its identity and its JSON
// form. Every object that uses the type refers to it by Key(); the GOD lists
// each component type once (its "components").
type ComponentSchema struct {
	// Group and Name identify the component type. Name defaults to the Go
	// type name; Group is the marker's group=, else the declaring package's
	// +game:group:name, else empty (see the +game:component marker and
	// [CheckKey] for the naming rule).
	Group string `json:"group,omitempty"`
	Name  string `json:"name"`

	// Doc is the doc comment of the Go type. Documentation only.
	Doc string `json:"doc,omitempty"`

	// GoType is the Go type, "importpath.Type". Documentation only.
	GoType string `json:"goType,omitempty"`

	// Schema describes the JSON form of the component.
	Schema *TypeSchema `json:"schema"`

	// Internal marks runtime state that editors do not show and do not
	// offer to add (+game:component:internal): its presence switches
	// behavior on or its values are only written by code, so a person
	// never edits it directly. It is still a component of files and saves.
	// Editors add it only through a feature.
	Internal bool `json:"internal,omitempty"`

	// RuntimeID is the runtime ID of the component type. It is only valid
	// for the current running instance of the program and is not persisted.
	RuntimeID ecs.ComponentID `json:"-"`

	// Decode unmarshals JSON into a value of the component type T (not *T).
	Decode func(json.RawMessage) (any, error) `json:"-"`
}

// Key returns the component's key: Name, or "Group.Name" (see [ComponentKey]).
func (c ComponentSchema) Key() string { return ComponentKey(c.Group, c.Name) }

var componentRegistry = struct {
	sync.RWMutex
	byKey map[string]ComponentSchema
}{byKey: map[string]ComponentSchema{}}

// RegisterComponent registers a component type under its key. Generated
// code calls it from init for every component type a package declares or
// uses, so the same type is often registered by several packages:
// registering an identical definition again is a no-op (Doc, schema
// descriptions and Decode are not compared).
//
// Panics with "god: component \"<key>\": <reason>" when the group or name
// breaks the naming rule ([CheckKey]), "god: component \"<key>\" has no
// schema" or "... has no decoder" for a nil Schema or Decode, "god: component
// \"<key>\" is used by two Go types" (naming both and suggesting a group)
// when the key is taken by a different Go type, and "god: component
// \"<key>\" registered twice with different definitions" when it is taken
// by the same type with a different schema.
func RegisterComponent(c ComponentSchema) {
	key := c.Key()
	switch {
	case CheckKey(c.Group, c.Name) != "":
		panic(fmt.Sprintf("god: component %q: %s", key, CheckKey(c.Group, c.Name)))
	case c.Schema == nil:
		panic(fmt.Sprintf("god: component %q has no schema", key))
	case c.Decode == nil:
		panic(fmt.Sprintf("god: component %q has no decoder", key))
	}

	componentRegistry.Lock()
	defer componentRegistry.Unlock()
	if prev, exists := componentRegistry.byKey[key]; exists {
		if prev.GoType != c.GoType {
			panic(fmt.Sprintf("god: component %q is used by two Go types, %s and %s; set a group on one of them (+game:group:name on its package or +game:component:group=...)", key, prev.GoType, c.GoType))
		}
		if prev.RuntimeID != c.RuntimeID || prev.Internal != c.Internal ||
			!reflect.DeepEqual(prev.Schema.WithoutDescriptions(), c.Schema.WithoutDescriptions()) {
			panic(fmt.Sprintf("god: component %q registered twice with different definitions", key))
		}
		return
	}
	componentRegistry.byKey[key] = c
}

// LookupComponent returns the component type registered as group and name
// (group "" for an ungrouped type).
func LookupComponent(group, name string) (ComponentSchema, bool) {
	componentRegistry.RLock()
	defer componentRegistry.RUnlock()
	c, ok := componentRegistry.byKey[ComponentKey(group, name)]
	return c, ok
}

// Components returns every registered component type, sorted by key, used
// by an object or not. Like [Schemas] it iterates a snapshot.
func Components() iter.Seq[ComponentSchema] {
	return func(yield func(ComponentSchema) bool) {
		componentRegistry.RLock()
		list := slices.Collect(maps.Values(componentRegistry.byKey))
		componentRegistry.RUnlock()
		slices.SortFunc(list, func(a, b ComponentSchema) int { return strings.Compare(a.Key(), b.Key()) })
		for _, c := range list {
			if !yield(c) {
				return
			}
		}
	}
}

// componentByType returns the registered component type whose values have
// Go type t. It decodes null for every registered type, so it is slow; Spawn
// caches what it finds.
func componentByType(t reflect.Type) (ComponentSchema, bool) {
	for c := range Components() {
		if zero, err := c.Decode(json.RawMessage("null")); err == nil && reflect.TypeOf(zero) == t {
			return c, true
		}
	}
	return ComponentSchema{}, false
}
