package goddoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/weakpixel/engine/runtime/god"
)

// supportedVersion is the only "version" of a GOD file wpix doc reads.
const supportedVersion = 0

// generatorName is the "generator" of the merged GOD that --format god
// writes. Directory walks skip such files, so a merged GOD in the specs
// folder is not read back as an input.
const generatorName = "wpix doc"

// document is the merged documentation of all loaded definition files. Every
// renderer works from it, so every format shows the same content.
type document struct {
	Title      string
	Components []*component // sorted by key
	Resources  []*component // of script libraries, sorted by key
	Features   []god.Feature
	Presets    []god.Preset // both sorted by key
}

// component is a component type, or a resource, which is described the same
// way.
type component struct {
	Group, Name string
	Key         string // "Name" or "group.Name", unique: used as title and anchor
	GoType      string
	Doc         string // type doc
	Type        string // one-line type, e.g. "object"
	Internal    bool   // run-time state editors hide
	Rows        []fieldRow
	Features    []string // keys of the features that list it, sorted
	Source      string   // definition file it came from first

	def god.ComponentSchema // as read, for --format god
}

// fieldRow is one line of a component's field table.
type fieldRow struct {
	Name        string // dotted path for nested fields
	Type        string
	Required    bool
	Nullable    bool
	Runtime     bool // x-runtime: playback or cache state, not authored data
	Description string
	Values      []god.EnumValue // x-enum members of the field (or its items or map values)
	Default     string          // the editor's initial value, as JSON (an enum by constant name); "" when none
}

// godFile is a GOD file: one package's (wpix gen) or a merged one (--format god).
type godFile struct {
	Version    int                   `json:"version"`
	Generator  string                `json:"generator"`
	Package    string                `json:"package,omitempty"`
	Components []god.ComponentSchema `json:"components"`
	Resources  []god.ComponentSchema `json:"resources,omitempty"`
	Features   []god.Feature         `json:"features,omitempty"`
	Presets    []god.Preset          `json:"presets,omitempty"`
}

// loadDocument reads and merges the definition files. Components, resources,
// features and presets merge by key: identical definitions (docs ignored) collapse
// into one, a different definition under the same key is an error naming
// both files. An "objects" array (GOD files from before object classes
// left the GOD) is ignored. All problems (unreadable file, bad JSON,
// unsupported version, conflicts) are reported together.
func loadDocument(title string, files []string) (*document, error) {
	sources, readErr := readSources(files)
	doc, err := mergeDocument(title, sources)
	if err := errors.Join(readErr, err); err != nil {
		return nil, err
	}
	return doc, nil
}

// readSources reads the files that can be read and reports the others.
func readSources(files []string) ([]Source, error) {
	var sources []Source
	var errs []error
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sources = append(sources, Source{Name: file, Data: data})
	}
	return sources, errors.Join(errs...)
}

// mergeDocument is loadDocument for texts.
func mergeDocument(title string, files []Source) (*document, error) {
	var errs []error
	comps, resources := map[string]*component{}, map[string]*component{}
	merge := func(into map[string]*component, what, source string, list []god.ComponentSchema) {
		for _, cs := range list {
			key := cs.Key()
			if prev := into[key]; prev == nil {
				into[key] = newComponent(cs, source)
			} else if !sameComponent(prev.def, cs) {
				errs = append(errs, fmt.Errorf("%s: %s %s differs from the one in %s", source, what, key, prev.Source))
			}
		}
	}

	var loaded []godFile
	var sources []string
	for _, file := range files {
		var f godFile
		if err := json.Unmarshal(file.Data, &f); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file.Name, err))
			continue
		}
		if f.Version != supportedVersion {
			errs = append(errs, fmt.Errorf("%s: unsupported version %d (want %d); regenerate with wpix gen", file.Name, f.Version, supportedVersion))
			continue
		}
		loaded = append(loaded, f)
		sources = append(sources, file.Name)
	}

	for i, f := range loaded {
		merge(comps, "component", sources[i], f.Components)
		merge(resources, "resource", sources[i], f.Resources)
	}
	features := map[string]god.Feature{}
	presets := map[string]god.Preset{}
	featureSrc, presetSrc := map[string]string{}, map[string]string{}
	for i, f := range loaded {
		for _, ft := range f.Features {
			key := ft.Key()
			if prev, ok := features[key]; ok {
				if !sameDefinition(prev, ft) {
					errs = append(errs, fmt.Errorf("%s: feature %s differs from the one in %s", sources[i], key, featureSrc[key]))
				}
				continue
			}
			features[key], featureSrc[key] = ft, sources[i]
		}
		for _, pr := range f.Presets {
			key := pr.Key()
			if prev, ok := presets[key]; ok {
				if !sameDefinition(prev, pr) {
					errs = append(errs, fmt.Errorf("%s: preset %s differs from the one in %s", sources[i], key, presetSrc[key]))
				}
				continue
			}
			presets[key], presetSrc[key] = pr, sources[i]
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	doc := &document{Title: title}
	for _, k := range slices.Sorted(maps.Keys(comps)) {
		doc.Components = append(doc.Components, comps[k])
	}
	for _, k := range slices.Sorted(maps.Keys(resources)) {
		doc.Resources = append(doc.Resources, resources[k])
	}
	for _, k := range slices.Sorted(maps.Keys(features)) {
		doc.Features = append(doc.Features, features[k])
		for _, c := range features[k].Components {
			if comp := comps[c.Component]; comp != nil && !slices.Contains(comp.Features, k) {
				comp.Features = append(comp.Features, k)
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(presets)) {
		doc.Presets = append(doc.Presets, presets[k])
	}
	return doc, nil
}

// sameDefinition compares two features or two presets, ignoring their
// documentation (doc, goType) and the formatting of their init JSON.
func sameDefinition(a, b any) bool {
	return reflect.DeepEqual(definitionShape(a), definitionShape(b))
}

// definitionShape is v as generic JSON without "doc" and "goType".
func definitionShape(v any) any {
	data, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	delete(m, "doc")
	delete(m, "goType")
	return m
}

// sameComponent compares two definitions of a component type, ignoring
// documentation.
func sameComponent(a, b god.ComponentSchema) bool {
	return a.GoType == b.GoType && a.Internal == b.Internal && reflect.DeepEqual(a.Schema.WithoutDescriptions(), b.Schema.WithoutDescriptions())
}

// newComponent builds the documentation of a component type.
func newComponent(cs god.ComponentSchema, source string) *component {
	c := &component{Group: cs.Group, Name: cs.Name, Key: cs.Key(), GoType: cs.GoType, Doc: cs.Doc, Internal: cs.Internal, Source: source, def: cs}
	if cs.Schema != nil {
		c.Type = typeString(cs.Schema)
		c.Rows = fieldRows(cs.Schema, "")
	}
	return c
}

// merged returns the merged GOD of doc (--format god): every component,
// feature and preset once, sorted by key, with documentation.
func (doc *document) merged() godFile {
	f := godFile{Version: supportedVersion, Generator: generatorName, Components: []god.ComponentSchema{}, Features: doc.Features, Presets: doc.Presets}
	for _, c := range doc.Components {
		f.Components = append(f.Components, c.def)
	}
	for _, r := range doc.Resources {
		f.Resources = append(f.Resources, r.def)
	}
	return f
}

// typeString is the one-line type of a schema for the field tables.
func typeString(s *god.TypeSchema) string {
	switch {
	case s == nil || s.PreserveUnknownFields:
		return "any"
	case s.GoType != "":
		return s.GoType
	case s.Type == "string" && s.Format == "byte":
		return "bytes"
	case s.Format == god.FormatCategories:
		return `collision categories (["name", ...])` // a bitmask at runtime
	case s.Type == "array":
		if s.MinItems != nil && s.MaxItems != nil && *s.MinItems == *s.MaxItems {
			return fmt.Sprintf("array[%d] of %s", *s.MaxItems, typeString(s.Items))
		}
		return "array of " + typeString(s.Items)
	case s.Type == "object" && s.AdditionalProperties != nil:
		return "map of " + typeString(s.AdditionalProperties)
	case s.Format == god.FormatEntity:
		return "reference to another object" // an object id in JSON, an ecs.Entity at runtime
	case s.Format == god.FormatColor:
		return `color ("#rrggbbaa")` // a packed gfx.Color at runtime
	case len(s.XEnum) > 0:
		names := make([]string, len(s.XEnum))
		for i, e := range s.XEnum {
			names[i] = e.Name
		}
		return "enum (" + strings.Join(names, ", ") + ")" // an integer in JSON
	case len(s.XValues) > 0:
		return "string (" + strings.Join(stringValues(s), ", ") + ")"
	case s.Format == "asset" && s.XAsset != "":
		return "asset (" + s.XAsset + ")" // a string key in JSON, a handle at runtime
	case s.Format != "":
		return s.Type + " (" + s.Format + ")"
	}
	return s.Type
}

// stringValues are the x-values of s, quoted.
func stringValues(s *god.TypeSchema) []string {
	out := make([]string, len(s.XValues))
	for i, v := range s.XValues {
		out[i] = strconv.Quote(v.Value)
	}
	return out
}

// enumOf returns the x-enum members of a property, its array items or its
// map values, or nil.
func enumOf(s *god.TypeSchema) []god.EnumValue {
	switch {
	case s == nil:
		return nil
	case len(s.XEnum) > 0:
		return s.XEnum
	case s.Items != nil:
		return enumOf(s.Items)
	}
	return enumOf(s.AdditionalProperties)
}

// fieldRows flattens the properties of an object schema into table rows;
// nested objects follow their parent with dotted names. Properties are sorted
// by name (the JSON does not keep struct order).
func fieldRows(s *god.TypeSchema, prefix string) []fieldRow {
	if s == nil || len(s.Properties) == 0 {
		return nil
	}
	names := make([]string, 0, len(s.Properties))
	for name := range s.Properties {
		names = append(names, name)
	}
	slices.Sort(names)

	var rows []fieldRow
	for _, name := range names {
		p := s.Properties[name]
		rows = append(rows, fieldRow{
			Name:        prefix + name,
			Type:        typeString(p),
			Required:    slices.Contains(s.Required, name),
			Nullable:    p.Nullable,
			Runtime:     p.XRuntime,
			Description: p.Description,
			Values:      enumOf(p),
			Default:     defaultString(p),
		})
		rows = append(rows, fieldRows(p, prefix+name+".")...)
	}
	return rows
}

// defaultString is the default of s as shown in the field tables: its JSON,
// or for an enum the name of the constant.
func defaultString(s *god.TypeSchema) string {
	if len(s.Default) == 0 {
		return ""
	}
	var n int64
	if json.Unmarshal(s.Default, &n) == nil {
		for _, e := range s.XEnum {
			if e.Value == n {
				return e.Name
			}
		}
	}
	var compact bytes.Buffer
	if json.Compact(&compact, s.Default) != nil {
		return string(s.Default)
	}
	return compact.String()
}
