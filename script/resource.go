package script

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"unsafe"

	"github.com/weakpixel/ecs"
)

// resourceType is a Go type that scripts reach as world.group.Name.
type resourceType struct {
	group, name string
	rtype       reflect.Type
	// get returns the World's resource of the type, or nil.
	get func(w *ecs.World) unsafe.Pointer
	// set stores a copy of the struct at p as the World's resource.
	set func(w *ecs.World, p unsafe.Pointer)
}

var resources = struct {
	sync.Mutex
	byKey map[string]*resourceType
}{byKey: map[string]*resourceType{}}

// RegisterResource makes the ECS resource of type T (a struct) reachable
// from scripts as world.group.Name: reading it gives a reference to the
// World's resource (nil when it is not set), writing its fields writes the
// resource, and assigning a value of the type replaces it with a copy
// (ecs.SetResource). Register resource types before [Install], like
// component types; registering the same type under the same key again is
// a no-op.
//
// Panics with "script: resource group and name must be identifiers" and
// "script: resource group:name registered twice with different types".
func RegisterResource[T any](group, name string) {
	if !isIdent(group) || !isIdent(name) {
		panic(fmt.Sprintf("script: resource group and name must be identifiers: %q, %q", group, name))
	}
	rt := reflect.TypeFor[T]()
	if rt.Kind() != reflect.Struct {
		panic("script: resource type must be a struct: " + rt.String())
	}
	key := group + ":" + name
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
		set: func(w *ecs.World, p unsafe.Pointer) {
			v := new(T)
			*v = *(*T)(p)
			ecs.SetResource(w, v)
		},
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

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if !(r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || (i > 0 && '0' <= r && r <= '9')) {
			return false
		}
	}
	return !strings.Contains(s, ":")
}
