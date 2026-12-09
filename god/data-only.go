package god

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
)

// dataOnly holds the component types that a GOD file names but no package
// of the running program registers. Nothing here has an ECS component type,
// so storage, views and decoding never see them.
var dataOnly = struct {
	sync.RWMutex
	components map[string]ComponentSchema
}{components: map[string]ComponentSchema{}}

// godFile is the part of a GOD file RegisterDataOnly reads.
type godFile struct {
	Version    int               `json:"version"`
	Components []ComponentSchema `json:"components"`
	Features   []Feature         `json:"features"`
	Presets    []Preset          `json:"presets"`
}

// RegisterDataOnly reads one GOD file (version 0) and records every
// component type it names that the program has not registered, as data
// only: [CheckComponents] accepts such a component key and checks its value
// against the schema of the file, and [DataOnlyComponent] returns the
// schema. Nothing is decoded or put into a world: [ObjectComponents], Bind
// and Serialize skip them as they skip any unregistered key. It also
// registers the file's features and presets (see [RegisterFeature]).
//
// An editor that opens a prefab without the game's code calls it for each
// GOD file of the project; a game never does. A registered component type
// always wins: an entry of the file for one is ignored, so a stale engine
// entry is harmless. Registering the same file again is a no-op; a
// data-only component of an earlier file is replaced by the same key of a
// later one.
//
// Keys follow [CheckKey]: a component without a group is as valid here as
// in [RegisterComponent], since the generator writes ungrouped keys by
// default. A bad entry (a key that breaks the rule, a component without a
// schema) is skipped and the rest of the file is still recorded; the
// returned error joins every problem. Input that is not a GOD file or has another version
// records nothing. It is safe for concurrent use.
func RegisterDataOnly(r io.Reader) error {
	var f godFile
	if err := json.NewDecoder(r).Decode(&f); err != nil {
		return fmt.Errorf("god: data-only file: %w", err)
	}
	if f.Version != 0 {
		return fmt.Errorf("god: data-only file: unsupported version %d", f.Version)
	}
	var errs []error
	dataOnly.Lock()
	defer dataOnly.Unlock()
	for i, c := range f.Components {
		if err := checkDataOnlyComponent(i, c); err != nil {
			errs = append(errs, err)
			continue
		}
		if _, ok := LookupComponent(c.Group, c.Name); ok {
			continue // registered wins
		}
		dataOnly.components[c.Key()] = c
	}
	errs = append(errs, registerFileFeatures(f.Features, f.Presets)...)
	return errors.Join(errs...)
}

// checkDataOnlyComponent reports why the component entry i of a GOD file
// cannot be recorded, or nil.
func checkDataOnlyComponent(i int, c ComponentSchema) error {
	if msg := CheckKey(c.Group, c.Name); msg != "" {
		return fmt.Errorf("god: data-only file: components[%d] %q: %s", i, c.Key(), msg)
	}
	if c.Schema == nil {
		return fmt.Errorf("god: data-only file: component %s has no schema", c.Key())
	}
	return nil
}

// DataOnlyComponent returns the schema of the data-only component type with
// key "Name" or "group.Name" (see [RegisterDataOnly]). It reports false for a
// registered component type, which [LookupComponent] returns, and for an
// unknown key. Decode and RuntimeID of the result are unset.
func DataOnlyComponent(key string) (ComponentSchema, bool) {
	if _, ok := registeredComponent(key); ok {
		return ComponentSchema{}, false
	}
	dataOnly.RLock()
	defer dataOnly.RUnlock()
	c, ok := dataOnly.components[key]
	return c, ok
}

// DataOnlyComponents returns the data-only component types, sorted by key.
func DataOnlyComponents() []ComponentSchema {
	dataOnly.RLock()
	defer dataOnly.RUnlock()
	var out []ComponentSchema
	for _, k := range slices.Sorted(maps.Keys(dataOnly.components)) {
		if _, ok := registeredComponent(k); !ok {
			out = append(out, dataOnly.components[k])
		}
	}
	return out
}

// checkDataOnly checks the value raw of the component with key k against
// its data-only schema. ok is false when k is no data-only component.
func checkDataOnly(k string, raw json.RawMessage) (err error, ok bool) {
	dataOnly.RLock()
	c, ok := dataOnly.components[k]
	dataOnly.RUnlock()
	if !ok || bytesIsNull(raw) {
		return nil, ok
	}
	if err := c.Schema.Validate(raw); err != nil {
		return fmt.Errorf("component %s: %w", k, err), true
	}
	return nil, true
}

func bytesIsNull(v json.RawMessage) bool { return strings.TrimSpace(string(v)) == "null" }
