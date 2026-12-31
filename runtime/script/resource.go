package script

import (
	"fmt"
	"reflect"
	"slices"
	"sync"
	"unsafe"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/god"
)

// resourceType is a Go type that scripts reach as res.Key.
type resourceType struct {
	group, name string
	rtype       reflect.Type
	// get returns the World's resource of the type, or nil.
	get func(w *ecs.World) unsafe.Pointer
}

// key is the resource's key: its name, or "group.name".
func (r *resourceType) key() string { return god.ComponentKey(r.group, r.name) }

var resources = struct {
	sync.Mutex
	byKey map[string]*resourceType
}{byKey: map[string]*resourceType{}}

// reservedResourceNames are kept for functions under res.
var reservedResourceNames = []string{"Get", "Set"}

// RegisterResource makes the ECS resource of type T (a struct) reachable
// from scripts as res.Name (group "") or res.group.Name. The field is
// read-only: reading it gives a reference to the World's resource, nil when
// it is not set, and writing its fields writes the resource, but scripts
// never create, replace or remove a resource of Go code; Go owns when it
// exists. (A script library declares its own with +game:resource.) Register resource types before [Install], like
// component types; registering the same type under the same key again is a
// no-op.
//
// group is "" or a lower-case word, name an identifier that starts upper
// case, as for component keys ([god.CheckKey]). The names Get and Set are
// reserved for functions under res.
//
// Panics with "script: resource <key>: <reason>" for a bad group or name,
// "script: resource name <name> is reserved", "script: resource type must
// be a struct" and "script: resource <key> registered twice with different
// types".
func RegisterResource[T any](group, name string) {
	key := god.ComponentKey(group, name)
	if msg := god.CheckKey(group, name); msg != "" {
		panic(fmt.Sprintf("script: resource %s: %s", key, msg))
	}
	if slices.Contains(reservedResourceNames, name) {
		panic("script: resource name " + name + " is reserved")
	}
	rt := reflect.TypeFor[T]()
	if rt.Kind() != reflect.Struct {
		panic("script: resource type must be a struct: " + rt.String())
	}
	resources.Lock()
	defer resources.Unlock()
	if old := resources.byKey[key]; old != nil {
		if old.rtype != rt {
			panic("script: resource " + key + " registered twice with different types")
		}
		return
	}
	resources.byKey[key] = &resourceType{
		group: group, name: name, rtype: rt,
		get: func(w *ecs.World) unsafe.Pointer { return unsafe.Pointer(ecs.GetResourceOrNil[T](w)) },
	}
}

// registeredResources returns the registered resource types.
func registeredResources() []*resourceType {
	resources.Lock()
	defer resources.Unlock()
	list := make([]*resourceType, 0, len(resources.byKey))
	for _, r := range resources.byKey {
		list = append(list, r)
	}
	return list
}
