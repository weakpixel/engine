package god

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sync"

	"github.com/weakpixel/ecs"
)

// schemaComponents serializes RegisterSchemaComponents, so two calls with
// the same component do not both build and register it.
var schemaComponents sync.Mutex

// RegisterSchemaComponents reads one GOD file (version 0) like
// [RegisterDataOnly], but makes each component type the program has not
// registered a real one: it builds a Go struct type from the schema
// ([SchemaComponentType]), registers it with the ECS
// (ecs.RegisterCompType) and with [RegisterComponent], with a Decode that
// unmarshals into the built type. [Deserialize], [ObjectComponents], Bind
// and Serialize then handle the component like one of a generated package,
// and engine code that works by reflection (tweens of fields by path,
// scripts) reaches its fields. No code of the game runs on it.
//
// The file rules are those of RegisterDataOnly: a registered component type
// wins (so registering the same file again is a no-op), a bad entry is
// skipped, and the file's features and presets are registered. A component
// whose schema SchemaComponentType cannot build is recorded as data only
// instead, and the reason is part of the returned error, which joins every
// problem. The GoType of a built component is empty. It is safe for
// concurrent use.
//
// An editor that opens a document without the game's code calls it for each
// GOD file of the project; a game never does.
func RegisterSchemaComponents(r io.Reader) error {
	var f godFile
	if err := json.NewDecoder(r).Decode(&f); err != nil {
		return fmt.Errorf("god: schema components file: %w", err)
	}
	if f.Version != 0 {
		return fmt.Errorf("god: schema components file: unsupported version %d", f.Version)
	}
	var errs []error
	schemaComponents.Lock()
	defer schemaComponents.Unlock()
	for i, c := range f.Components {
		if err := checkDataOnlyComponent(i, c); err != nil {
			errs = append(errs, err)
			continue
		}
		if _, ok := LookupComponent(c.Group, c.Name); ok {
			continue // registered wins
		}
		if err := registerSchemaComponent(c); err != nil {
			errs = append(errs, fmt.Errorf("god: component %s is data only: %w", c.Key(), err))
			dataOnly.Lock()
			dataOnly.components[c.Key()] = c
			dataOnly.Unlock()
		}
	}
	errs = append(errs, registerFileFeatures(f.Features, f.Presets)...)
	return errors.Join(errs...)
}

// registerSchemaComponent builds c's type and registers it with the ECS and
// the component registry.
func registerSchemaComponent(c ComponentSchema) error {
	t, err := SchemaComponentType(c.Key(), c.Schema)
	if err != nil {
		return err
	}
	c.GoType = ""
	c.RuntimeID = ecs.RegisterCompType(t)
	c.Decode = func(data json.RawMessage) (any, error) {
		p := reflect.New(t)
		if err := json.Unmarshal(data, p.Interface()); err != nil {
			return nil, err
		}
		return p.Elem().Interface(), nil
	}
	RegisterComponent(c)
	return nil
}
