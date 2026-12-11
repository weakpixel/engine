package god

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"math"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SchemaComponent is embedded first in every struct type that
// [SchemaComponentType] builds. It has no size and no JSON. Its struct tag
// holds the component key (`god:"<key>"`), which gives each component its
// own Go type: reflect.StructOf returns the same type for equal field
// lists, and two components with the same fields must not share an ECS
// component ID. Embedded, it is invisible to code that walks named fields.
type SchemaComponent struct{}

var (
	rawMessageType = reflect.TypeFor[json.RawMessage]()
	schemaTagType  = reflect.TypeFor[SchemaComponent]()
)

// SchemaType returns a Go type whose JSON form is described by s, for
// programs that have the schema of a type but not its code. It is the
// inverse of what the generator does, close enough that encoding/json
// round-trips the schema's values:
//
//   - an object with Properties is a struct with one exported field per
//     property, in x-order and then by name, tagged `json:"<property>"`;
//     a property name that starts lower case gets an upper-case field name,
//     and one that is not a Go identifier is an error;
//   - an object with AdditionalProperties is a map[string]T; an object with
//     neither is struct{};
//   - an array is []T, or [N]T when minItems equals maxItems;
//   - number is float32 (format float) or float64; integer is int32 or
//     int64 by format, narrowed by minimum and maximum to the Go integer
//     type the generator writes them for (uint8, int16, uint32, ...);
//   - boolean, string (format asset: the key as written, except for the
//     handles of SchemaComponentType) and format byte ([]byte);
//   - format entity is ecs.Entity, which the codec maps between object ids
//     and entities like a field of a game type;
//   - a schema of a registered value type ([RegisterValueType]) is that
//     type;
//   - x-preserve-unknown-fields, x-go-type, x-entity-refs and a schema
//     without a type are json.RawMessage: the value as written;
//   - nullable makes a pointer, except for slices, maps, ecs.Entity and
//     json.RawMessage, which have their own null.
//
// x-runtime properties are fields like any other. Errors carry $-paths and
// are joined. The cost is a walk of s and reflect.StructOf per struct.
func SchemaType(s *TypeSchema) (reflect.Type, error) {
	var errs []error
	t := schemaType(s, "$", &errs)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return t, nil
}

// SchemaComponentType is [SchemaType] for the schema of component key: the
// schema must be an object with Properties (or none, for a tag component),
// and the struct starts with an embedded [SchemaComponent] tagged with key.
// Its asset properties of a known kind are handle fields
// ([SetAssetHandleTypes]).
func SchemaComponentType(key string, s *TypeSchema) (reflect.Type, error) {
	if s == nil || s.Type != "object" || s.AdditionalProperties != nil || s.Nullable {
		return nil, fmt.Errorf("$: a component schema must be an object with properties")
	}
	var errs []error
	tag := reflect.StructField{
		Name:      "SchemaComponent",
		Type:      schemaTagType,
		Anonymous: true,
		Tag:       reflect.StructTag(fmt.Sprintf(`json:"-" god:%q`, key)),
	}
	t := structType(s, "$", []reflect.StructField{tag}, true, &errs)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return t, nil
}

func schemaType(s *TypeSchema, path string, errs *[]error) reflect.Type {
	t := baseType(s, path, errs)
	if s != nil && s.Nullable && nullablePointer(t) {
		return reflect.PointerTo(t)
	}
	return t
}

// nullablePointer reports whether a nullable value of type t needs a
// pointer to hold null.
func nullablePointer(t reflect.Type) bool {
	switch {
	case t == rawMessageType, t == entityType:
		return false
	case t.Kind() == reflect.Slice, t.Kind() == reflect.Map:
		return false
	}
	return true
}

func baseType(s *TypeSchema, path string, errs *[]error) reflect.Type {
	switch {
	case s == nil, s.PreserveUnknownFields, s.GoType != "", s.XEntityRefs:
		return rawMessageType
	case s.Format == FormatEntity:
		return entityType
	}
	if t, ok := valueTypeOf(s); ok {
		return t
	}
	switch s.Type {
	case "boolean":
		return reflect.TypeFor[bool]()
	case "string":
		if s.Format == "byte" {
			return reflect.TypeFor[[]byte]()
		}
		return reflect.TypeFor[string]()
	case "number":
		if s.Format == "float" {
			return reflect.TypeFor[float32]()
		}
		return reflect.TypeFor[float64]()
	case "integer":
		return integerType(s)
	case "array":
		elem := schemaType(s.Items, path+"[]", errs)
		if s.MinItems != nil && s.MaxItems != nil && *s.MinItems == *s.MaxItems {
			return reflect.ArrayOf(*s.MinItems, elem)
		}
		return reflect.SliceOf(elem)
	case "object":
		if s.AdditionalProperties != nil {
			return reflect.MapOf(reflect.TypeFor[string](), schemaType(s.AdditionalProperties, path+"{}", errs))
		}
		return structType(s, path, nil, false, errs)
	case "":
		return rawMessageType
	}
	*errs = append(*errs, fmt.Errorf("%s: unknown type %q", path, s.Type))
	return rawMessageType
}

// integerType maps an integer schema to the Go type the generator writes
// it for: format int32 with the bounds of an 8, 16 or 32-bit type is that
// type, int64 with minimum 0 is uint64.
func integerType(s *TypeSchema) reflect.Type {
	if s.Format != "int32" {
		if s.Minimum != nil && *s.Minimum == 0 {
			return reflect.TypeFor[uint64]()
		}
		return reflect.TypeFor[int64]()
	}
	if s.Minimum == nil || s.Maximum == nil {
		return reflect.TypeFor[int32]()
	}
	for _, t := range []reflect.Type{
		reflect.TypeFor[int8](), reflect.TypeFor[uint8](),
		reflect.TypeFor[int16](), reflect.TypeFor[uint16](),
		reflect.TypeFor[uint32](),
	} {
		lo, hi := intBounds(t)
		if *s.Minimum == lo && *s.Maximum == hi {
			return t
		}
	}
	return reflect.TypeFor[int32]()
}

// intBounds returns the smallest and largest value of the integer type t.
func intBounds(t reflect.Type) (lo, hi float64) {
	bits := float64(t.Bits())
	if t.Kind() >= reflect.Uint && t.Kind() <= reflect.Uintptr {
		return 0, math.Pow(2, bits) - 1
	}
	return -math.Pow(2, bits-1), math.Pow(2, bits-1) - 1
}

// structType builds the struct of an object schema's Properties after the
// fields in head. assets makes asset properties of known kinds handles
// (SetAssetHandleTypes); only a component's own properties are resolved.
func structType(s *TypeSchema, path string, head []reflect.StructField, assets bool, errs *[]error) reflect.Type {
	fields := head
	byGoName := map[string]string{}
	for _, f := range head {
		byGoName[f.Name] = "(embedded " + f.Name + ")"
	}
	for _, name := range propertyOrder(s) {
		goName, ok := fieldName(name)
		if !ok {
			*errs = append(*errs, fmt.Errorf("%s.%s: property name is not a Go identifier", path, name))
			continue
		}
		if prev, dup := byGoName[goName]; dup {
			*errs = append(*errs, fmt.Errorf("%s.%s: field name %s is also the field of property %s", path, name, goName, prev))
			continue
		}
		byGoName[goName] = name
		if h := assetHandleType(s.Properties[name]); assets && h != nil {
			fields = append(fields, reflect.StructField{Name: goName, Type: h, Tag: `json:"-"`})
			continue
		}
		fields = append(fields, reflect.StructField{
			Name: goName,
			Type: schemaType(s.Properties[name], path+"."+name, errs),
			Tag:  reflect.StructTag(fmt.Sprintf("json:%q", name)),
		})
	}
	return reflect.StructOf(fields)
}

// propertyOrder returns the property names of s: those of x-order first,
// in that order, then the rest sorted.
func propertyOrder(s *TypeSchema) []string {
	var out []string
	seen := map[string]bool{}
	for _, name := range s.XOrder {
		if _, ok := s.Properties[name]; ok && !seen[name] {
			out, seen[name] = append(out, name), true
		}
	}
	var rest []string
	for name := range s.Properties {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}

// fieldName returns the exported Go field name of property name: name
// itself with its first letter in upper case. It fails for a name that is
// not a Go identifier, or one that has no upper-case form, such as "_x".
func fieldName(name string) (string, bool) {
	if !token.IsIdentifier(name) {
		return "", false
	}
	r, size := utf8.DecodeRuneInString(name)
	out := string(unicode.ToUpper(r)) + name[size:]
	return out, token.IsExported(out) && !strings.HasPrefix(out, "_")
}
